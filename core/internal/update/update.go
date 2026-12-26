// Package update installs new versions of the Mac app. Releases keep the
// format the Tauri updater reads, so existing installs can update to this app
// and this app keeps updating from the same releases: a gzip tar of
// studyPal.app, its minisign signature, and a latest.json naming both.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"aead.dev/minisign"

	"github.com/BurstWhite/studyPal/core/internal/fault"
)

const (
	// endpoint announces the latest release. The apps before 0.3.0 read the
	// same URL.
	endpoint = "https://github.com/BurstWhite/studyPal/releases/latest/download/latest.json"
	// platformKey is this app's entry in latest.json: Macs with Apple silicon.
	platformKey = "darwin-aarch64"
	// bundleName is the app bundle every release archive holds.
	bundleName = "studyPal.app"

	manifestTimeout = 30 * time.Second
	maxManifestSize = 1 << 20
)

// writeAccess is W_OK from <unistd.h>, which the syscall package does not export.
const writeAccess = 2

// Limits on what an update may take, as variables so that tests can lower them.
var (
	maxArchiveSize  int64 = 256 << 20
	maxUnpackedSize int64 = 1 << 30
)

// Release is a newer version that can be installed.
type Release struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Current string `json:"current"`
}

// manifest is latest.json. Its shape is the one the Tauri updater reads.
type manifest struct {
	Version   string           `json:"version"`
	Notes     string           `json:"notes"`
	PubDate   string           `json:"pub_date"`
	Platforms map[string]build `json:"platforms"`
}

// build is the archive for one platform.
type build struct {
	Signature string `json:"signature"`
	URL       string `json:"url"`
}

// offer is a release newer than the running app that has a build for this Mac.
type offer struct {
	Release
	url       string
	signature string
}

// Service checks for updates of the app bundle at appPath and installs them.
type Service struct {
	current  string
	appPath  string
	client   *http.Client
	endpoint string
	pubkey   minisign.PublicKey
	// allowHTTP is for tests, which serve releases from a local http server.
	allowHTTP bool
	// rename moves bundles. Tests replace it to make the swap fail.
	rename     func(oldpath, newpath string) error
	installing sync.Mutex
}

// New returns a service for the app at appPath, which runs as version current.
// transport carries the requests; nil means the default transport.
func New(current, appPath string, transport http.RoundTripper) *Service {
	return &Service{
		current:  current,
		appPath:  appPath,
		client:   &http.Client{Transport: transport},
		endpoint: endpoint,
		pubkey:   releaseKey,
		rename:   os.Rename,
	}
}

// Check reports the newest release if it is newer than the running app, and
// nil when the app is up to date.
func (s *Service) Check(ctx context.Context) (*Release, error) {
	found, err := s.available(ctx)
	if err != nil || found == nil {
		return nil, err
	}
	return &found.Release, nil
}

// Install downloads the newest release, verifies it, and replaces the app
// bundle with it. The running app keeps running; the caller relaunches it.
func (s *Service) Install(ctx context.Context) error {
	if !s.installing.TryLock() {
		return fault.Conflict("正在安装更新，请稍候")
	}
	defer s.installing.Unlock()

	found, err := s.available(ctx)
	if err != nil {
		return err
	}
	if found == nil {
		return fault.NotFound("已经是最新版本，没有可安装的更新")
	}
	if err := s.checkWritable(); err != nil {
		return err
	}

	// The staging directory sits next to the app, so that moving the bundle
	// in and out of it is a rename on one volume.
	staging, err := os.MkdirTemp(filepath.Dir(s.appPath), ".studypal-update-")
	if err != nil {
		return fault.With(http.StatusInternalServerError, "安装更新失败：%v", err)
	}
	// Set when the old app could not be put back and must stay on disk.
	keepStaging := false
	defer func() {
		if !keepStaging {
			os.RemoveAll(staging)
		}
	}()

	archive := filepath.Join(staging, bundleName+".tar.gz")
	if err := s.download(ctx, found.url, archive); err != nil {
		return err
	}
	if err := verifyFile(s.pubkey, archive, found.signature, found.Version); err != nil {
		return err
	}
	bundle, err := unpack(archive, filepath.Join(staging, "new"))
	if err != nil {
		return err
	}
	if err := checkBundle(bundle, found.Version); err != nil {
		return err
	}

	// The old app is moved into the staging directory, so removing that
	// directory at the end removes the old app too.
	backup := filepath.Join(staging, "old")
	if err := s.rename(s.appPath, backup); err != nil {
		return fault.With(http.StatusInternalServerError, "安装更新失败：%v", err)
	}
	if err := s.rename(bundle, s.appPath); err != nil {
		if restoreErr := s.rename(backup, s.appPath); restoreErr != nil {
			keepStaging = true
			return fault.With(http.StatusInternalServerError, "安装更新失败，旧版本也没能放回原处，它保存在 %s", backup)
		}
		return fault.With(http.StatusInternalServerError, "安装更新失败：%v", err)
	}
	return nil
}

// available returns the release newer than the running app, or nil when there
// is none.
func (s *Service) available(ctx context.Context) (*offer, error) {
	current, err := parseVersion(s.current)
	if err != nil {
		return nil, err
	}
	latest, err := s.fetchManifest(ctx)
	if err != nil {
		return nil, err
	}
	announced, err := parseVersion(latest.Version)
	if err != nil {
		return nil, fault.With(http.StatusBadGateway, "更新信息中的版本号不正确")
	}
	if announced.compare(current) <= 0 {
		return nil, nil
	}
	build, ok := latest.Platforms[platformKey]
	if !ok || build.URL == "" || build.Signature == "" {
		return nil, fault.With(http.StatusBadGateway, "更新服务器上没有适用于这台 Mac 的更新包")
	}
	return &offer{
		Release:   Release{Version: latest.Version, Notes: latest.Notes, Current: s.current},
		url:       build.URL,
		signature: build.Signature,
	}, nil
}

func (s *Service) fetchManifest(ctx context.Context) (manifest, error) {
	ctx, cancel := context.WithTimeout(ctx, manifestTimeout)
	defer cancel()
	body, err := s.get(ctx, s.endpoint)
	if err != nil {
		return manifest{}, err
	}
	defer body.Close()
	data, err := io.ReadAll(&capped{r: body, left: maxManifestSize})
	if err != nil {
		return manifest{}, fault.With(http.StatusBadGateway, "无法读取更新信息")
	}
	var latest manifest
	if err := json.Unmarshal(data, &latest); err != nil {
		return manifest{}, fault.With(http.StatusBadGateway, "更新信息格式不正确")
	}
	return latest, nil
}

// get starts a GET request for link. The caller closes the body.
func (s *Service) get(ctx context.Context, link string) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, fault.With(http.StatusBadGateway, "更新地址不正确")
	}
	response, err := s.client.Do(request)
	if err != nil {
		return nil, fault.With(http.StatusBadGateway, "无法连接更新服务器，请检查网络连接")
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fault.With(http.StatusBadGateway, "更新服务器返回错误（%d）", response.StatusCode)
	}
	return response.Body, nil
}

// download saves the archive at link into file. The address must be https:
// the signature is what keeps a tampered archive from installing, and https
// keeps the download private.
func (s *Service) download(ctx context.Context, link, file string) error {
	if !s.secureURL(link) {
		return fault.With(http.StatusBadGateway, "更新包地址必须是 https")
	}
	body, err := s.get(ctx, link)
	if err != nil {
		return err
	}
	defer body.Close()
	out, err := os.Create(file)
	if err != nil {
		return fault.With(http.StatusInternalServerError, "安装更新失败：%v", err)
	}
	_, err = io.Copy(out, &capped{r: body, left: maxArchiveSize})
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	switch {
	case errors.Is(err, errTooLarge):
		return fault.With(http.StatusBadGateway, "更新包过大，已取消安装")
	case err != nil:
		return fault.With(http.StatusBadGateway, "下载更新包失败：%v", err)
	}
	return nil
}

func (s *Service) secureURL(link string) bool {
	parsed, err := url.Parse(link)
	if err != nil {
		return false
	}
	return parsed.Scheme == "https" || (s.allowHTTP && parsed.Scheme == "http")
}

// verifyFile checks the archive in file against its signature.
func verifyFile(pub minisign.PublicKey, file, signature, version string) error {
	f, err := os.Open(file)
	if err != nil {
		return fault.With(http.StatusInternalServerError, "安装更新失败：%v", err)
	}
	defer f.Close()
	return Verify(pub, f, signature, version)
}

// checkWritable refuses to install over an app that cannot be replaced. That
// is the case for an app run from a disk image or from a translocated copy,
// both read-only, so the user has to move the app first.
func (s *Service) checkWritable() error {
	for _, path := range []string{filepath.Dir(s.appPath), s.appPath} {
		if err := syscall.Access(path, writeAccess); err != nil {
			return fault.With(http.StatusConflict, "studyPal 所在的位置不能更新。请先把 studyPal 移到「应用程序」文件夹，再从那里打开并更新")
		}
	}
	return nil
}
