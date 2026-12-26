package update

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aead.dev/minisign"
)

// The testdata is a throwaway key pair from `tauri signer generate` with an
// empty password, and payload.bin with its signature from
// `tauri signer sign --app-version 0.3.0`, all in the Tauri CLI's own formats.
// The key and the signature were made at unix time 1798015861.
const (
	testPayloadName = "payload.bin"
	testVersion     = "0.3.0"
	testUnixTime    = 1798015861
)

func testdata(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// tauriPublicKey reads the public key the Tauri CLI wrote for the testdata key.
func tauriPublicKey(t *testing.T) minisign.PublicKey {
	t.Helper()
	key, err := parsePublicKey(strings.TrimSpace(testdata(t, "throwaway.key.pub")))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestVerifiesSignatureMadeByTauriCLI(t *testing.T) {
	pub := tauriPublicKey(t)
	payload := testdata(t, testPayloadName)
	signature := strings.TrimSpace(testdata(t, testPayloadName+".sig"))

	if err := Verify(pub, strings.NewReader(payload), signature, testVersion); err != nil {
		t.Fatalf("the Tauri CLI's signature does not verify: %v", err)
	}
	if err := Verify(pub, strings.NewReader(payload+"!"), signature, testVersion); err == nil {
		t.Error("tampered bytes verified")
	}
	if err := Verify(pub, strings.NewReader(payload), signature, "0.3.1"); err == nil {
		t.Error("a signature for 0.3.0 verified as 0.3.1")
	}
	otherPub, _ := keys(t)
	if err := Verify(otherPub, strings.NewReader(payload), signature, testVersion); err == nil {
		t.Error("a signature verified with another key")
	}
}

func TestSignerLoadsTauriKeyAndMakesTheSameSignature(t *testing.T) {
	key, err := LoadSigningKey(strings.TrimSpace(testdata(t, "throwaway.key")), "")
	if err != nil {
		t.Fatal(err)
	}
	payload := testdata(t, testPayloadName)
	signature, err := Sign(key, strings.NewReader(payload), testPayloadName, testVersion, time.Unix(testUnixTime, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(tauriPublicKey(t), strings.NewReader(payload), signature, testVersion); err != nil {
		t.Fatalf("our signature does not verify with the Tauri public key: %v", err)
	}

	// The CLI's Ed25519 signature is randomized, so its bytes differ from ours
	// for the same input. What must match is the framing: the algorithm and key
	// ID at the start of the signature line, and the trusted comment.
	cli := strings.Split(decodeText(t, testdata(t, testPayloadName+".sig")), "\n")
	ours := strings.Split(decodeText(t, signature), "\n")
	if ours[1][:12] != cli[1][:12] || ours[2] != cli[2] {
		t.Errorf("framing differs from the CLI's:\n%s\nwant\n%s", strings.Join(ours, "\n"), strings.Join(cli, "\n"))
	}
}

// decodeText returns the minisign text inside a base64 .sig or key file.
func decodeText(t *testing.T, encoded string) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSignatureNamesFileAndVersionInTrustedComment(t *testing.T) {
	key, err := LoadSigningKey(strings.TrimSpace(testdata(t, "throwaway.key")), "")
	if err != nil {
		t.Fatal(err)
	}
	signature, err := Sign(key, strings.NewReader("archive"), "studyPal.app.tar.gz", "0.3.0", time.Unix(testUnixTime, 0))
	if err != nil {
		t.Fatal(err)
	}
	var parsed minisign.Signature
	if err := parsed.UnmarshalText([]byte(decodeText(t, signature))); err != nil {
		t.Fatal(err)
	}
	const want = "timestamp:1798015861\tfile:studyPal.app.tar.gz\tversion:0.3.0"
	if parsed.TrustedComment != want {
		t.Fatalf("trusted comment %q, want %q", parsed.TrustedComment, want)
	}
	if parsed.Algorithm != minisign.HashEdDSA {
		t.Fatalf("algorithm %x, want the prehashed one the Tauri verifier requires", parsed.Algorithm)
	}
}

func TestLoadSigningKeyRejectsWrongPassword(t *testing.T) {
	encoded := strings.TrimSpace(testdata(t, "throwaway.key"))
	if _, err := LoadSigningKey(encoded, "not-the-password"); err == nil {
		t.Error("a key opened with the wrong password")
	}
	if _, err := LoadSigningKey("!!! not base64", ""); err == nil {
		t.Error("garbage loaded as a key")
	}
}

func TestSignRejectsBadVersionAndNonEdDSAKey(t *testing.T) {
	key, err := LoadSigningKey(strings.TrimSpace(testdata(t, "throwaway.key")), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Sign(key, strings.NewReader("x"), "a", "v0.3.0", time.Now()); err == nil {
		t.Error("a version with a v prefix was signed")
	}
	_, slh, err := minisign.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Sign(slh, strings.NewReader("x"), "a", "0.3.0", time.Now()); err == nil {
		t.Error("an SLH-DSA key was accepted for the updater")
	}
}

// Installed apps accept updates from this key only, so it can never change.
func TestReleaseKeyIsTheOneInstalledAppsTrust(t *testing.T) {
	if id := PublicKey().ID(); id != 0x32192ACB1C426009 {
		t.Errorf("release key is %X", id)
	}
	if PublicKey().Algorithm() != minisign.EdDSA {
		t.Error("the release key is not an Ed25519 key")
	}
}
