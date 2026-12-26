package update

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"aead.dev/minisign"

	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
)

// publicKeyFile is the release signing key: base64 of the minisign public
// key file. The apps before 0.3.0 have the same key built in. Only the holder
// of the matching secret key can publish an update.
const publicKeyFile = "dW50cnVzdGVkIGNvbW1lbnQ6IG1pbmlzaWduIHB1YmxpYyBrZXk6IDMyMTkyQUNCMUM0MjYwMDkKUldRSllFSWN5eW9aTWlNSS81UitOOUJ5Si94dndHc21OcFVSRDVLZFRFd3ZoZEhsMkdJUnhRbWMK"

var releaseKey = func() minisign.PublicKey {
	key, err := parsePublicKey(publicKeyFile)
	if err != nil {
		// The constant is checked by the tests, so this cannot fail in a build that passes them.
		panic(err)
	}
	return key
}()

// errSignature is the answer for any archive that does not carry a valid
// signature from the release key.
var errSignature = fault.With(http.StatusBadGateway, "更新包签名校验失败，已取消安装")

// PublicKey returns the key that release signatures are checked against.
func PublicKey() minisign.PublicKey { return releaseKey }

func parsePublicKey(encoded string) (minisign.PublicKey, error) {
	file, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return minisign.PublicKey{}, err
	}
	var key minisign.PublicKey
	if err := key.UnmarshalText(file); err != nil {
		return minisign.PublicKey{}, err
	}
	return key, nil
}

// LoadSigningKey opens a secret key the way the Tauri CLI writes it: base64 of
// the encrypted minisign key file. password is "" for a key whose password is
// empty, which is still encrypted.
func LoadSigningKey(encoded, password string) (minisign.PrivateKey, error) {
	file, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return minisign.PrivateKey{}, errors.New("the signing key is not base64")
	}
	key, err := minisign.DecryptKey(password, file)
	if err != nil {
		return minisign.PrivateKey{}, errors.New("the signing key cannot be opened with this password")
	}
	return key, nil
}

// Sign signs an archive the way the Tauri CLI does for updater artifacts, so
// that the Tauri app and this one both accept it: a prehashed minisign
// signature whose trusted comment names the file and the version. It returns
// the content of the .sig file, which is also the signature field of
// latest.json.
func Sign(key minisign.PrivateKey, archive io.Reader, fileName, version string, when time.Time) (string, error) {
	if key.Algorithm() != minisign.EdDSA {
		return "", errors.New("the signing key must be an Ed25519 key")
	}
	if _, err := parseVersion(version); err != nil {
		return "", err
	}
	reader := minisign.NewReader(archive)
	if _, err := io.Copy(io.Discard, reader); err != nil {
		return "", err
	}
	trusted := fmt.Sprintf("timestamp:%d\tfile:%s\tversion:%s", when.Unix(), fileName, version)
	text := reader.SignWithComments(key, trusted, "signature from studyPal release key")
	return base64.StdEncoding.EncodeToString(text), nil
}

// Verify checks an archive against its signature (the .sig content, as Sign
// returns it) and against the version announced for the archive. The
// signature must come from pub and must have been made for that version.
// Nothing in the archive should be trusted until Verify returns nil.
func Verify(pub minisign.PublicKey, archive io.Reader, signature, version string) error {
	text, err := base64.StdEncoding.DecodeString(strings.TrimSpace(signature))
	if err != nil {
		return errSignature
	}
	var parsed minisign.Signature
	if err := parsed.UnmarshalText(text); err != nil {
		return errSignature
	}
	reader := minisign.NewReader(archive)
	if _, err := io.Copy(io.Discard, reader); err != nil {
		return fault.With(http.StatusInternalServerError, "读取更新包失败：%v", err)
	}
	if !reader.Verify(pub, text) {
		return errSignature
	}
	// The trusted comment is only authentic once the signature has checked out.
	if !slices.Contains(strings.Split(parsed.TrustedComment, "\t"), "version:"+version) {
		return fault.With(http.StatusBadGateway, "更新包签名不是为版本 %s 制作的，已取消安装", version)
	}
	return nil
}

// LatestJSON returns the latest.json for one release: the version, its notes,
// and for this Mac the archive's URL and its signature (the .sig content).
func LatestJSON(version, notes, link, signature string, when time.Time) ([]byte, error) {
	data, err := jsonx.MarshalIndent(manifest{
		Version:   version,
		Notes:     notes,
		PubDate:   when.UTC().Format(time.RFC3339),
		Platforms: map[string]build{platformKey: {Signature: signature, URL: link}},
	})
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
