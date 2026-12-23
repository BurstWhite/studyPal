package update

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// errTooLarge is returned by capped readers once their limit is passed.
var errTooLarge = errors.New("too large")

// capped reads from r and fails with errTooLarge once more than left bytes
// have come through.
type capped struct {
	r    io.Reader
	left int64
}

func (c *capped) Read(p []byte) (int, error) {
	if c.left < 0 {
		return 0, errTooLarge
	}
	// Reading one byte past the limit is what detects an overrun.
	if int64(len(p)) > c.left+1 {
		p = p[:c.left+1]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	if c.left < 0 {
		return 0, errTooLarge
	}
	return n, err
}

// unpack extracts the release archive into dest, which must not exist yet,
// and returns the path of the app bundle inside it. Only what an app bundle
// needs is accepted: directories, regular files and symbolic links. Every
// entry must lie inside the bundle, and every link must point inside it.
func unpack(archive, dest string) (string, error) {
	file, err := os.Open(archive)
	if err != nil {
		return "", fault.With(http.StatusInternalServerError, "安装更新失败：%v", err)
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return "", errBadArchive
	}
	defer gz.Close()

	if err := os.Mkdir(dest, 0o755); err != nil {
		return "", fault.With(http.StatusInternalServerError, "安装更新失败：%v", err)
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return "", fault.With(http.StatusInternalServerError, "安装更新失败：%v", err)
	}
	defer root.Close()

	tarball := tar.NewReader(&capped{r: gz, left: maxUnpackedSize})
	for {
		header, err := tarball.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", archiveError(err)
		}
		if err := extract(root, tarball, header); err != nil {
			return "", err
		}
	}
	return filepath.Join(dest, bundleName), nil
}

var errBadArchive = fault.With(http.StatusBadGateway, "更新包已损坏，已取消安装")

// archiveError turns a failure while reading the archive into a message.
func archiveError(err error) error {
	if errors.Is(err, errTooLarge) {
		return fault.With(http.StatusBadGateway, "更新包解压后过大，已取消安装")
	}
	return errBadArchive
}

func unsafeEntry(name string) error {
	return fault.With(http.StatusBadGateway, "更新包含有不允许的路径 %q，已取消安装", name)
}

// extract writes one archive entry into root.
func extract(root *os.Root, body io.Reader, header *tar.Header) error {
	if header.Typeflag == tar.TypeXGlobalHeader {
		return nil
	}
	name, err := entryName(header.Name)
	if err != nil {
		return err
	}
	switch header.Typeflag {
	case tar.TypeDir:
		if err := ensureDir(root, name); err != nil {
			return err
		}
		// The owner keeps write access, so that the rest of the bundle can
		// still be written and the old bundle can still be removed.
		return chmod(root, name, header.FileInfo().Mode().Perm()|0o700)
	case tar.TypeReg:
		if err := ensureDir(root, path.Dir(name)); err != nil {
			return err
		}
		return writeFile(root, name, body, header.FileInfo().Mode().Perm())
	case tar.TypeSymlink:
		if !linkStaysInside(header.Linkname) {
			return unsafeEntry(header.Name)
		}
		if err := ensureDir(root, path.Dir(name)); err != nil {
			return err
		}
		if err := root.Symlink(header.Linkname, name); err != nil {
			return archiveError(err)
		}
		return nil
	default:
		// Hard links, devices and FIFOs have no place in an app bundle.
		return unsafeEntry(header.Name)
	}
}

// entryName returns the cleaned name of an archive entry, which must be
// relative and inside the bundle.
func entryName(raw string) (string, error) {
	for _, part := range strings.Split(raw, "/") {
		if part == ".." {
			return "", unsafeEntry(raw)
		}
	}
	name := path.Clean(raw)
	if strings.HasPrefix(raw, "/") || (name != bundleName && !strings.HasPrefix(name, bundleName+"/")) {
		return "", unsafeEntry(raw)
	}
	return name, nil
}

// linkStaysInside reports whether a symbolic link target stays inside the
// bundle wherever the link sits. The target must be relative and have no
// ".." part: then following it from any directory of the bundle leads to a
// place in the bundle, even through other links.
func linkStaysInside(target string) bool {
	if target == "" || strings.HasPrefix(target, "/") {
		return false
	}
	for _, part := range strings.Split(target, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// ensureDir creates dir and its missing parents inside root.
func ensureDir(root *os.Root, dir string) error {
	if dir == "." {
		return nil
	}
	if err := root.MkdirAll(dir, 0o755); err != nil {
		return archiveError(err)
	}
	return nil
}

// writeFile creates name inside root with the given permissions. The file is
// created without overwriting, so an entry cannot replace an earlier one.
func writeFile(root *os.Root, name string, body io.Reader, perm fs.FileMode) error {
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return archiveError(err)
	}
	_, err = io.Copy(file, body)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return archiveError(err)
	}
	return chmod(root, name, perm)
}

func chmod(root *os.Root, name string, perm fs.FileMode) error {
	if err := root.Chmod(name, perm); err != nil {
		return archiveError(err)
	}
	return nil
}

// checkBundle checks that an unpacked bundle is an app of the announced
// version: it has an Info.plist, an executable, and the version the plist
// names. The last check stops an old, validly signed archive from being
// installed as a newer version.
func checkBundle(bundle, announced string) error {
	plist := filepath.Join(bundle, "Contents", "Info.plist")
	if info, err := os.Stat(plist); err != nil || !info.Mode().IsRegular() {
		return fault.With(http.StatusBadGateway, "更新包结构不正确：缺少 %s/Contents/Info.plist", bundleName)
	}
	executable := filepath.Join(bundle, "Contents", "MacOS", "studyPal")
	if info, err := os.Stat(executable); err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return fault.With(http.StatusBadGateway, "更新包结构不正确：缺少可执行的 %s/Contents/MacOS/studyPal", bundleName)
	}
	found, err := bundleVersion(plist)
	if err != nil {
		return fault.With(http.StatusBadGateway, "更新包里的 Info.plist 无法读取，已取消安装")
	}
	if found != announced {
		return fault.With(http.StatusBadGateway, "更新包内的应用版本（%s）与发布的版本（%s）不一致，已取消安装", found, announced)
	}
	return nil
}
