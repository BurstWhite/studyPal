package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aead.dev/minisign"

	"github.com/BurstWhite/studyPal/core/internal/update"
)

// The secret key is the throwaway Tauri key pair in the update package's
// testdata, with an empty password.
const testKeyPath = "../../internal/update/testdata/throwaway.key"

func testEnv(t *testing.T, password string) func(string) string {
	t.Helper()
	key, err := os.ReadFile(testKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{
		"TAURI_SIGNING_PRIVATE_KEY":          strings.TrimSpace(string(key)),
		"TAURI_SIGNING_PRIVATE_KEY_PASSWORD": password,
	}
	return func(name string) string { return values[name] }
}

// testPublicKey is the public key of the throwaway key pair.
func testPublicKey(t *testing.T) minisign.PublicKey {
	t.Helper()
	encoded, err := os.ReadFile("../../internal/update/testdata/throwaway.key.pub")
	if err != nil {
		t.Fatal(err)
	}
	file, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil {
		t.Fatal(err)
	}
	var pub minisign.PublicKey
	if err := pub.UnmarshalText(file); err != nil {
		t.Fatal(err)
	}
	return pub
}

// fixture makes an archive to release and an empty output directory.
func fixture(t *testing.T) (archive, out string) {
	t.Helper()
	dir := t.TempDir()
	archive = filepath.Join(dir, "studyPal.app.tar.gz")
	if err := os.WriteFile(archive, []byte("pretend this is a gzip tar"), 0o644); err != nil {
		t.Fatal(err)
	}
	return archive, filepath.Join(dir, "release")
}

func mustOpen(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return file
}

func releaseArgs(archive, out string) []string {
	return []string{
		"-archive", archive,
		"-version", "0.3.0",
		"-url", "https://github.com/BurstWhite/studyPal/releases/download/v0.3.0/studyPal.app.tar.gz",
		"-notes", "修复若干问题",
		"-out", out,
	}
}

func TestWritesSignedReleaseFiles(t *testing.T) {
	archive, out := fixture(t)
	var stdout bytes.Buffer
	if err := run(releaseArgs(archive, out), testEnv(t, ""), testPublicKey(t), &stdout); err != nil {
		t.Fatal(err)
	}

	sig, err := os.ReadFile(filepath.Join(out, "studyPal.app.tar.gz.sig"))
	if err != nil {
		t.Fatal(err)
	}
	if err := update.Verify(testPublicKey(t), mustOpen(t, archive), string(sig), "0.3.0"); err != nil {
		t.Fatalf("the written signature does not verify: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(out, "latest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var latest struct {
		Version   string `json:"version"`
		Notes     string `json:"notes"`
		PubDate   string `json:"pub_date"`
		Platforms map[string]struct {
			Signature string `json:"signature"`
			URL       string `json:"url"`
		} `json:"platforms"`
	}
	if err := json.Unmarshal(data, &latest); err != nil {
		t.Fatal(err)
	}
	build := latest.Platforms["darwin-aarch64"]
	if latest.Version != "0.3.0" || latest.Notes != "修复若干问题" || latest.PubDate == "" ||
		build.Signature != string(sig) || build.URL != "https://github.com/BurstWhite/studyPal/releases/download/v0.3.0/studyPal.app.tar.gz" {
		t.Fatalf("latest.json is %s", data)
	}
	if got := strings.Split(strings.TrimSpace(stdout.String()), "\n"); len(got) != 2 {
		t.Errorf("printed %q, want the two file paths", stdout.String())
	}
}

func TestWritesNothingWhenSignatureDoesNotVerify(t *testing.T) {
	archive, out := fixture(t)
	otherPub, _, err := minisign.GenerateEdDSAKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	err = run(releaseArgs(archive, out), testEnv(t, ""), otherPub, &bytes.Buffer{})
	if err == nil {
		t.Fatal("a signature from another key was accepted")
	}
	if _, statErr := os.Stat(out); statErr == nil {
		entries, _ := os.ReadDir(out)
		t.Fatalf("output directory was created with %d entries", len(entries))
	}
}

func TestDoesNotRevealKeyOrPassword(t *testing.T) {
	archive, out := fixture(t)
	env := testEnv(t, "the-wrong-password")
	var stdout bytes.Buffer
	err := run(releaseArgs(archive, out), env, testPublicKey(t), &stdout)
	if err == nil {
		t.Fatal("a key opened with the wrong password")
	}
	for _, secret := range []string{"the-wrong-password", env("TAURI_SIGNING_PRIVATE_KEY")} {
		if strings.Contains(err.Error(), secret) || strings.Contains(stdout.String(), secret) {
			t.Fatal("output contains the key or the password")
		}
	}
}

func TestRefusesMissingKeyAndInsecureURL(t *testing.T) {
	archive, out := fixture(t)
	noKey := func(string) string { return "" }
	if err := run(releaseArgs(archive, out), noKey, testPublicKey(t), &bytes.Buffer{}); err == nil {
		t.Error("released without a signing key")
	}

	args := releaseArgs(archive, out)
	args[5] = "http://example.com/studyPal.app.tar.gz"
	if err := run(args, testEnv(t, ""), testPublicKey(t), &bytes.Buffer{}); err == nil {
		t.Error("accepted a download URL that is not https")
	}
}
