package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aead.dev/minisign"

	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// tarEntry is one entry of a test archive.
type tarEntry struct {
	header tar.Header
	body   []byte
}

func dirEntry(name string) tarEntry {
	return tarEntry{header: tar.Header{Name: name, Typeflag: tar.TypeDir, Mode: 0o755}}
}

func fileEntry(name string, mode int64, body string) tarEntry {
	return tarEntry{header: tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: mode}, body: []byte(body)}
}

func linkEntry(name, target string) tarEntry {
	return tarEntry{header: tar.Header{Name: name, Typeflag: tar.TypeSymlink, Linkname: target, Mode: 0o777}}
}

// bundle is a minimal studyPal.app whose Info.plist names version.
func bundle(version string) []tarEntry {
	return []tarEntry{
		dirEntry("studyPal.app/"),
		dirEntry("studyPal.app/Contents/"),
		fileEntry("studyPal.app/Contents/Info.plist", 0o644, plistXML(version)),
		dirEntry("studyPal.app/Contents/MacOS/"),
		fileEntry("studyPal.app/Contents/MacOS/studyPal", 0o755, "studyPal "+version),
	}
}

// plistXML is an Info.plist with a nested dictionary whose key repeats the
// one that counts, so that only the top level may be read.
func plistXML(version string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>SomeNested</key>
	<dict><key>CFBundleShortVersionString</key><string>9.9.9</string></dict>
	<key>CFBundleShortVersionString</key>
	<string>` + version + `</string>
</dict>
</plist>
`
}

// archiveOf returns the gzip tar of entries.
func archiveOf(t *testing.T, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		header := entry.header
		if header.Typeflag == tar.TypeReg {
			header.Size = int64(len(entry.body))
		}
		if err := tw.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(entry.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// writeTree writes entries below root, the way an installed app looks.
func writeTree(t *testing.T, root string, entries []tarEntry) {
	t.Helper()
	for _, entry := range entries {
		path := filepath.Join(root, entry.header.Name)
		switch entry.header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatal(err)
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, entry.body, fileMode(entry.header.Mode)); err != nil {
				t.Fatal(err)
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(entry.header.Linkname, path); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// installedApp returns the path of a studyPal.app at version 0.2.1 inside a
// writable Applications folder.
func installedApp(t *testing.T) string {
	t.Helper()
	parent := filepath.Join(t.TempDir(), "Applications")
	writeTree(t, parent, bundle("0.2.1"))
	return filepath.Join(parent, bundleName)
}

// keys makes a release key pair. The secret key is used unencrypted here,
// since the tests do not go through the Tauri key file.
func keys(t *testing.T) (minisign.PublicKey, minisign.PrivateKey) {
	t.Helper()
	pub, priv, err := minisign.GenerateEdDSAKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

// publish serves a release. latest.json announces announced and carries a
// signature made by key over signed for signedVersion; the archive served is
// served, which may differ from signed to simulate tampering.
func publish(t *testing.T, key minisign.PrivateKey, announced, signedVersion string, signed, served []byte) *httptest.Server {
	t.Helper()
	signature, err := Sign(key, bytes.NewReader(signed), bundleName+".tar.gz", signedVersion, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/latest.json", func(w http.ResponseWriter, r *http.Request) {
		data, err := LatestJSON(announced, "修复若干问题", "http://"+r.Host+"/studyPal.app.tar.gz", signature, time.Now())
		if err != nil {
			t.Error(err)
		}
		w.Write(data)
	})
	mux.HandleFunc("/studyPal.app.tar.gz", func(w http.ResponseWriter, r *http.Request) {
		w.Write(served)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

// releaseService returns a service for the app at appPath, running as version
// current and updating from server.
func releaseService(server *httptest.Server, pub minisign.PublicKey, current, appPath string) *Service {
	s := New(current, appPath, server.Client().Transport)
	s.endpoint = server.URL + "/latest.json"
	s.pubkey = pub
	s.allowHTTP = true
	return s
}

// installedVersion reads the version and executable text of the app at path.
func installedVersion(t *testing.T, appPath string) (string, string) {
	t.Helper()
	version, err := bundleVersion(filepath.Join(appPath, "Contents", "Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.ReadFile(filepath.Join(appPath, "Contents", "MacOS", "studyPal"))
	if err != nil {
		t.Fatal(err)
	}
	return version, string(executable)
}

// requireUnchanged checks that the installed app is still the 0.2.1 one and
// that no update files were left beside it.
func requireUnchanged(t *testing.T, appPath string) {
	t.Helper()
	version, executable := installedVersion(t, appPath)
	if version != "0.2.1" || executable != "studyPal 0.2.1" {
		t.Fatalf("app changed: version %q, executable %q", version, executable)
	}
	requireOnly(t, filepath.Dir(appPath), bundleName)
}

// requireOnly checks that dir holds exactly the named entries.
func requireOnly(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	if strings.Join(got, ",") != strings.Join(names, ",") {
		t.Fatalf("%s holds %v, want %v", dir, got, names)
	}
}

// messageOf returns the user-facing message and status of a fault error.
func messageOf(t *testing.T, err error) *fault.Error {
	t.Helper()
	var faulted *fault.Error
	if !errors.As(err, &faulted) {
		t.Fatalf("error %v is not a fault", err)
	}
	return faulted
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCheckReportsOnlyNewerReleases(t *testing.T) {
	pub, priv := keys(t)
	for _, tc := range []struct {
		announced string
		newer     bool
	}{
		{"0.2.1", false},
		{"0.2.0", false},
		{"0.2.2", true},
		{"0.10.0", true},
	} {
		server := publish(t, priv, tc.announced, tc.announced, archiveOf(t, bundle(tc.announced)), nil)
		s := releaseService(server, pub, "0.2.1", "/unused/studyPal.app")
		release, err := s.Check(context.Background())
		if err != nil {
			t.Fatalf("announced %s: %v", tc.announced, err)
		}
		if !tc.newer {
			if release != nil {
				t.Errorf("announced %s: got release %+v, want none", tc.announced, release)
			}
			continue
		}
		if release == nil || release.Version != tc.announced || release.Current != "0.2.1" || release.Notes != "修复若干问题" {
			t.Errorf("announced %s: got %+v", tc.announced, release)
		}
	}
}

func TestCheckRejectsReleaseWithoutBuildForThisMac(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"version":"0.3.0","notes":"","platforms":{"windows-x86_64":{"signature":"x","url":"https://example.com/x"}}}`))
	}))
	t.Cleanup(server.Close)
	pub, _ := keys(t)
	s := releaseService(server, pub, "0.2.1", "/unused/studyPal.app")
	if _, err := s.Check(context.Background()); err == nil {
		t.Fatal("expected an error for a release without a build for this Mac")
	}
}

func TestCheckReportsNetworkFailureInChinese(t *testing.T) {
	s := New("0.2.1", "/unused/studyPal.app", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("offline")
	}))
	_, err := s.Check(context.Background())
	if got := messageOf(t, err); got.Status != http.StatusBadGateway || !strings.Contains(got.Message, "无法连接更新服务器") {
		t.Fatalf("got %d %q", got.Status, got.Message)
	}
}

func TestInstallReplacesTheApp(t *testing.T) {
	pub, priv := keys(t)
	appPath := installedApp(t)
	archive := archiveOf(t, bundle("0.3.0"))
	server := publish(t, priv, "0.3.0", "0.3.0", archive, archive)

	if err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	version, executable := installedVersion(t, appPath)
	if version != "0.3.0" || executable != "studyPal 0.3.0" {
		t.Fatalf("installed version %q, executable %q", version, executable)
	}
	requireOnly(t, filepath.Dir(appPath), bundleName)
}

func TestInstallReadsBinaryInfoPlist(t *testing.T) {
	const plutil = "/usr/bin/plutil"
	if _, err := os.Stat(plutil); err != nil {
		t.Skip("plutil is not available")
	}
	xmlPlist := filepath.Join(t.TempDir(), "Info.plist")
	if err := os.WriteFile(xmlPlist, []byte(plistXML("0.3.0")), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(plutil, "-convert", "binary1", xmlPlist).CombinedOutput(); err != nil {
		t.Fatalf("plutil: %v: %s", err, out)
	}
	binary, err := os.ReadFile(xmlPlist)
	if err != nil {
		t.Fatal(err)
	}
	entries := bundle("0.3.0")
	entries[2].body = binary

	pub, priv := keys(t)
	appPath := installedApp(t)
	archive := archiveOf(t, entries)
	server := publish(t, priv, "0.3.0", "0.3.0", archive, archive)
	if err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if version, _ := installedVersion(t, appPath); version != "0.3.0" {
		t.Fatalf("installed version %q", version)
	}
}

func TestInstallKeepsExecutableBitsAndInsideLinks(t *testing.T) {
	pub, priv := keys(t)
	appPath := installedApp(t)
	entries := append(bundle("0.3.0"), linkEntry("studyPal.app/Contents/MacOS/alias", "studyPal"))
	archive := archiveOf(t, entries)
	server := publish(t, priv, "0.3.0", "0.3.0", archive, archive)

	if err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(appPath, "Contents", "MacOS", "studyPal"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("executable mode %v, want 0755", info.Mode().Perm())
	}
	target, err := os.Readlink(filepath.Join(appPath, "Contents", "MacOS", "alias"))
	if err != nil || target != "studyPal" {
		t.Errorf("alias points to %q (%v), want studyPal", target, err)
	}
}

func TestInstallRefusesUnsafeArchives(t *testing.T) {
	pub, priv := keys(t)
	outside := filepath.Join(t.TempDir(), "outside")
	for _, tc := range []struct {
		name  string
		entry tarEntry
	}{
		{"parent traversal", fileEntry("studyPal.app/../../escaped.txt", 0o644, "x")},
		{"traversal after a directory", fileEntry("studyPal.app/Contents/../../../escaped.txt", 0o644, "x")},
		{"absolute path", fileEntry(outside, 0o644, "x")},
		{"other top-level entry", fileEntry("other.app/evil", 0o644, "x")},
		{"absolute symlink target", linkEntry("studyPal.app/Contents/link", "/etc/passwd")},
		{"symlink escaping the bundle", linkEntry("studyPal.app/Contents/link", "../../../escaped")},
		{"symlink with a parent part", linkEntry("studyPal.app/Contents/MacOS/link", "../../../..")},
		{"hard link", tarEntry{header: tar.Header{Name: "studyPal.app/Contents/copy", Typeflag: tar.TypeLink, Linkname: "studyPal.app/Contents/Info.plist"}}},
		{"device", tarEntry{header: tar.Header{Name: "studyPal.app/Contents/dev", Typeflag: tar.TypeChar}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			appPath := installedApp(t)
			archive := archiveOf(t, append(bundle("0.3.0"), tc.entry))
			server := publish(t, priv, "0.3.0", "0.3.0", archive, archive)
			err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background())
			if got := messageOf(t, err); !strings.Contains(got.Message, "不允许的路径") {
				t.Fatalf("got %q", got.Message)
			}
			requireUnchanged(t, appPath)
			if _, err := os.Lstat(filepath.Join(filepath.Dir(appPath), "..", "escaped.txt")); err == nil {
				t.Error("an entry was written outside the bundle")
			}
		})
	}
}

func TestInstallRefusesIncompleteBundle(t *testing.T) {
	pub, priv := keys(t)
	appPath := installedApp(t)
	entries := bundle("0.3.0")[:4] // no executable
	archive := archiveOf(t, entries)
	server := publish(t, priv, "0.3.0", "0.3.0", archive, archive)
	err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background())
	if got := messageOf(t, err); !strings.Contains(got.Message, "结构不正确") {
		t.Fatalf("got %q", got.Message)
	}
	requireUnchanged(t, appPath)
}

func TestInstallRefusesTamperedArchive(t *testing.T) {
	pub, priv := keys(t)
	appPath := installedApp(t)
	good := archiveOf(t, bundle("0.3.0"))
	tampered := append([]byte(nil), good...)
	tampered[len(tampered)/2] ^= 0xff
	server := publish(t, priv, "0.3.0", "0.3.0", good, tampered)
	err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background())
	if got := messageOf(t, err); !strings.Contains(got.Message, "签名校验失败") {
		t.Fatalf("got %q", got.Message)
	}
	requireUnchanged(t, appPath)
}

func TestInstallRefusesArchiveSignedByAnotherKey(t *testing.T) {
	pub, _ := keys(t)
	_, otherPriv := keys(t)
	appPath := installedApp(t)
	archive := archiveOf(t, bundle("0.3.0"))
	server := publish(t, otherPriv, "0.3.0", "0.3.0", archive, archive)
	err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background())
	if got := messageOf(t, err); !strings.Contains(got.Message, "签名校验失败") {
		t.Fatalf("got %q", got.Message)
	}
	requireUnchanged(t, appPath)
}

func TestInstallRefusesSignatureMadeForAnotherVersion(t *testing.T) {
	pub, priv := keys(t)
	appPath := installedApp(t)
	archive := archiveOf(t, bundle("0.3.0"))
	// The archive is validly signed, but for 0.2.9, while latest.json announces 0.3.0.
	server := publish(t, priv, "0.3.0", "0.2.9", archive, archive)
	err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background())
	if got := messageOf(t, err); !strings.Contains(got.Message, "不是为版本 0.3.0 制作的") {
		t.Fatalf("got %q", got.Message)
	}
	requireUnchanged(t, appPath)
}

func TestInstallRefusesOldArchiveOfferedAsNew(t *testing.T) {
	pub, priv := keys(t)
	appPath := installedApp(t)
	// A correctly signed 0.2.9 archive, announced and signed as 0.3.0.
	archive := archiveOf(t, bundle("0.2.9"))
	server := publish(t, priv, "0.3.0", "0.3.0", archive, archive)
	err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background())
	if got := messageOf(t, err); !strings.Contains(got.Message, "不一致") {
		t.Fatalf("got %q", got.Message)
	}
	requireUnchanged(t, appPath)
}

func TestInstallRestoresTheAppWhenTheSwapFails(t *testing.T) {
	pub, priv := keys(t)
	appPath := installedApp(t)
	archive := archiveOf(t, bundle("0.3.0"))
	server := publish(t, priv, "0.3.0", "0.3.0", archive, archive)
	s := releaseService(server, pub, "0.2.1", appPath)
	calls := 0
	s.rename = func(oldpath, newpath string) error {
		calls++
		// Calls: move the old app aside (1), move the new one in (2, fails), move the old one back (3).
		if calls == 2 {
			return errors.New("injected failure")
		}
		return os.Rename(oldpath, newpath)
	}
	if err := s.Install(context.Background()); err == nil {
		t.Fatal("swap failure was not reported")
	}
	requireUnchanged(t, appPath)
}

func TestInstallKeepsTheOldAppWhenItCannotBeRestored(t *testing.T) {
	pub, priv := keys(t)
	appPath := installedApp(t)
	archive := archiveOf(t, bundle("0.3.0"))
	server := publish(t, priv, "0.3.0", "0.3.0", archive, archive)
	s := releaseService(server, pub, "0.2.1", appPath)
	calls := 0
	s.rename = func(oldpath, newpath string) error {
		calls++
		// Calls: move the old app aside (1), move the new one in (2) and move
		// the old one back (3); the last two fail.
		if calls >= 2 {
			return errors.New("injected failure")
		}
		return os.Rename(oldpath, newpath)
	}
	got := messageOf(t, s.Install(context.Background()))
	if !strings.Contains(got.Message, "保存在") {
		t.Fatalf("got %q", got.Message)
	}
	// Nothing is in place, and the old app is kept in the staging directory.
	entries, err := os.ReadDir(filepath.Dir(appPath))
	if err != nil || len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), ".studypal-update-") {
		t.Fatalf("parent holds %v (%v), want only the staging directory", entries, err)
	}
	staging := filepath.Join(filepath.Dir(appPath), entries[0].Name())
	data, err := os.ReadFile(filepath.Join(staging, "old", "Contents", "MacOS", "studyPal"))
	if err != nil || string(data) != "studyPal 0.2.1" {
		t.Fatalf("old app not kept in staging: %q %v", data, err)
	}
}

func TestInstallWhenUpToDate(t *testing.T) {
	pub, priv := keys(t)
	appPath := installedApp(t)
	archive := archiveOf(t, bundle("0.2.1"))
	server := publish(t, priv, "0.2.1", "0.2.1", archive, archive)
	err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background())
	if got := messageOf(t, err); got.Status != http.StatusNotFound {
		t.Fatalf("got status %d %q", got.Status, got.Message)
	}
	requireUnchanged(t, appPath)
}

func TestInstallRefusesConcurrentInstall(t *testing.T) {
	pub, _ := keys(t)
	appPath := installedApp(t)
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	s := releaseService(server, pub, "0.2.1", appPath)
	s.installing.Lock()
	defer s.installing.Unlock()
	err := s.Install(context.Background())
	if got := messageOf(t, err); got.Status != http.StatusConflict {
		t.Fatalf("got status %d %q", got.Status, got.Message)
	}
}

func TestInstallRefusesAppThatCannotBeReplaced(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	pub, priv := keys(t)
	appPath := installedApp(t)
	archive := archiveOf(t, bundle("0.3.0"))
	server := publish(t, priv, "0.3.0", "0.3.0", archive, archive)
	parent := filepath.Dir(appPath)
	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(parent, 0o755) })

	err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background())
	if got := messageOf(t, err); got.Status != http.StatusConflict || !strings.Contains(got.Message, "「应用程序」") {
		t.Fatalf("got status %d %q", got.Status, got.Message)
	}
}

func TestInstallRequiresHTTPSDownloads(t *testing.T) {
	pub, priv := keys(t)
	appPath := installedApp(t)
	archive := archiveOf(t, bundle("0.3.0"))
	server := publish(t, priv, "0.3.0", "0.3.0", archive, archive)
	s := releaseService(server, pub, "0.2.1", appPath)
	s.allowHTTP = false
	err := s.Install(context.Background())
	if got := messageOf(t, err); !strings.Contains(got.Message, "https") {
		t.Fatalf("got %q", got.Message)
	}
	requireUnchanged(t, appPath)
}

func TestInstallRefusesOversizedArchive(t *testing.T) {
	pub, priv := keys(t)
	appPath := installedApp(t)
	archive := archiveOf(t, bundle("0.3.0"))
	server := publish(t, priv, "0.3.0", "0.3.0", archive, archive)
	defer func(size int64) { maxArchiveSize = size }(maxArchiveSize)
	maxArchiveSize = 64
	err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background())
	if got := messageOf(t, err); !strings.Contains(got.Message, "过大") {
		t.Fatalf("got %q", got.Message)
	}
	requireUnchanged(t, appPath)
}

func TestInstallRefusesArchiveThatUnpacksTooLarge(t *testing.T) {
	pub, priv := keys(t)
	appPath := installedApp(t)
	archive := archiveOf(t, bundle("0.3.0"))
	server := publish(t, priv, "0.3.0", "0.3.0", archive, archive)
	defer func(size int64) { maxUnpackedSize = size }(maxUnpackedSize)
	maxUnpackedSize = 1024
	err := releaseService(server, pub, "0.2.1", appPath).Install(context.Background())
	if got := messageOf(t, err); !strings.Contains(got.Message, "解压后过大") {
		t.Fatalf("got %q", got.Message)
	}
	requireUnchanged(t, appPath)
}

func TestPlistStringReadsOnlyTopLevelKeys(t *testing.T) {
	version, found, err := plistString([]byte(plistXML("0.3.0")), "CFBundleShortVersionString")
	if err != nil || !found || version != "0.3.0" {
		t.Fatalf("got %q %v %v", version, found, err)
	}
	_, found, err = plistString([]byte(`<plist><dict><key>Other</key><dict><key>CFBundleShortVersionString</key><string>1.0.0</string></dict></dict></plist>`), "CFBundleShortVersionString")
	if err != nil || found {
		t.Fatalf("nested key was read: found %v, err %v", found, err)
	}
}

func TestLatestJSONCarriesWhatTheUpdaterReads(t *testing.T) {
	when := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	data, err := LatestJSON("0.3.0", "修复", "https://example.com/studyPal.app.tar.gz", "c2ln", when)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Version   string `json:"version"`
		Notes     string `json:"notes"`
		PubDate   string `json:"pub_date"`
		Platforms map[string]struct {
			Signature string `json:"signature"`
			URL       string `json:"url"`
		} `json:"platforms"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	build := got.Platforms["darwin-aarch64"]
	if got.Version != "0.3.0" || got.Notes != "修复" || got.PubDate != "2026-12-23T08:00:00Z" ||
		build.Signature != "c2ln" || build.URL != "https://example.com/studyPal.app.tar.gz" {
		t.Fatalf("latest.json is %s", data)
	}
}

// fileMode converts a tar mode to the permissions of a written test file.
func fileMode(mode int64) os.FileMode { return os.FileMode(mode).Perm() }
