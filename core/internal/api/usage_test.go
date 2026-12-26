package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestMacRoutesAreAbsentOnThePhone(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/api/usage", "/api/usage/claude-bridge/preview", "/api/update"} {
		f.expectError(f.do("GET", path, ""), http.StatusNotFound, "not found")
	}
}

func TestUsageWithoutTools(t *testing.T) {
	f := newDesktop(t)
	response := f.do("GET", "/api/usage", "")
	var report struct {
		Claude, Codex struct{ Found bool }
	}
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil || response.Code != http.StatusOK {
		t.Fatalf("status %d, %v: %s", response.Code, err, response.Body)
	}
	if report.Claude.Found || report.Codex.Found {
		t.Errorf("found tools in empty folders: %s", response.Body)
	}
}

func TestClaudeBridge(t *testing.T) {
	f := newDesktop(t)
	settings := filepath.Join(os.Getenv("STUDYPAL_CLAUDE_HOME"), "settings.json")
	before := "{\n  \"model\": \"opus\"\n}\n"
	if err := os.WriteFile(settings, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		data, err := os.ReadFile(settings)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	if response := f.do("GET", "/api/usage/claude-bridge/preview", ""); response.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", response.Code, response.Body)
	}
	for _, body := range []string{"", "{}", `{"consent":"true"}`, `{"consent":false}`} {
		f.expectError(f.do("POST", "/api/usage/claude-bridge", body), http.StatusBadRequest,
			"需要明确同意才能修改 Claude Code 的设置")
	}
	if read() != before {
		t.Fatal("settings changed without consent")
	}

	response := f.do("POST", "/api/usage/claude-bridge", `{"consent":true}`)
	var installed struct{ Backup *string }
	if err := json.Unmarshal(response.Body.Bytes(), &installed); err != nil || installed.Backup == nil {
		t.Fatalf("install: %d %s", response.Code, response.Body)
	}
	f.expectError(f.do("POST", "/api/usage/claude-bridge", `{"consent":true}`), http.StatusConflict, "已经启用了")

	f.expect(f.do("DELETE", "/api/usage/claude-bridge", ""), http.StatusOK, `{"ok":true}`)
	if read() != before {
		t.Errorf("settings after uninstall:\n%s", read())
	}
}
