// Command studypal-release signs a studyPal app archive for the updater and
// writes the two files to publish next to it: the .sig file and latest.json.
//
//	studypal-release -archive dist/studyPal.app.tar.gz -version 0.3.0 \
//	  -url https://github.com/BurstWhite/studyPal/releases/download/v0.3.0/studyPal.app.tar.gz \
//	  -notes "..." -out dist
//
// The secret key comes from TAURI_SIGNING_PRIVATE_KEY and
// TAURI_SIGNING_PRIVATE_KEY_PASSWORD, the same secrets the Tauri release
// action reads. Nothing is written unless the signature checks out against
// the public key built into the app.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"aead.dev/minisign"

	"github.com/BurstWhite/studyPal/core/internal/update"
)

func main() {
	if err := run(os.Args[1:], os.Getenv, update.PublicKey(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "studypal-release:", err)
		os.Exit(1)
	}
}

// run signs the archive and writes the release files. pub is the key the
// signature must verify against.
func run(args []string, getenv func(string) string, pub minisign.PublicKey, stdout io.Writer) error {
	flags := flag.NewFlagSet("studypal-release", flag.ContinueOnError)
	archive := flags.String("archive", "", "path of studyPal.app.tar.gz")
	version := flags.String("version", "", "version being released, such as 0.3.0")
	link := flags.String("url", "", "https URL the archive will be published at")
	notes := flags.String("notes", "", "release notes shown to the user")
	out := flags.String("out", "", "directory for the .sig file and latest.json")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *archive == "" || *version == "" || *link == "" || *out == "" {
		return errors.New("-archive, -version, -url and -out are required")
	}
	if !strings.HasPrefix(*link, "https://") {
		return errors.New("-url must be an https URL")
	}

	encoded := getenv("TAURI_SIGNING_PRIVATE_KEY")
	if encoded == "" {
		return errors.New("TAURI_SIGNING_PRIVATE_KEY is not set")
	}
	key, err := update.LoadSigningKey(encoded, getenv("TAURI_SIGNING_PRIVATE_KEY_PASSWORD"))
	if err != nil {
		return err
	}

	signature, err := signFile(key, *archive, *version)
	if err != nil {
		return err
	}
	if err := verifyFile(pub, *archive, signature, *version); err != nil {
		return fmt.Errorf("the signature does not verify with the app's public key, so nothing was written: %w", err)
	}
	latest, err := update.LatestJSON(*version, *notes, *link, signature, time.Now())
	if err != nil {
		return err
	}

	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	sigPath := filepath.Join(*out, filepath.Base(*archive)+".sig")
	latestPath := filepath.Join(*out, "latest.json")
	if err := os.WriteFile(sigPath, []byte(signature), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(latestPath, latest, 0o644); err != nil {
		return err
	}
	fmt.Fprintln(stdout, sigPath)
	fmt.Fprintln(stdout, latestPath)
	return nil
}

func signFile(key minisign.PrivateKey, archive, version string) (string, error) {
	file, err := os.Open(archive)
	if err != nil {
		return "", err
	}
	defer file.Close()
	return update.Sign(key, file, filepath.Base(archive), version, time.Now())
}

func verifyFile(pub minisign.PublicKey, archive, signature, version string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	return update.Verify(pub, file, signature, version)
}
