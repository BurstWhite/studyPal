package usage

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// isConflict reports whether err is a 409 with the given message.
func isConflict(err error, message string) bool {
	var failure *fault.Error
	return errors.As(err, &failure) && failure.Status == 409 && failure.Message == message
}

// bridgeFixture is a service whose Claude home and data folder are temporary.
type bridgeFixture struct {
	svc      *Service
	settings string
	dataDir  string
}

func newBridgeFixture(t *testing.T) bridgeFixture {
	t.Helper()
	dir := t.TempDir()
	claudeHome := filepath.Join(dir, "claude")
	dataDir := filepath.Join(dir, "data with 'quote")
	return bridgeFixture{
		svc:      New(dataDir, claudeHome, filepath.Join(dir, "codex")),
		settings: filepath.Join(claudeHome, "settings.json"),
		dataDir:  dataDir,
	}
}

func (f bridgeFixture) writeSettings(t *testing.T, text string) {
	t.Helper()
	writeText(t, f.settings, text)
}

// settingsMap decodes the settings file.
func (f bridgeFixture) settingsMap(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(f.settings)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// runScript runs the installed script with input on stdin, as Claude Code does.
func (f bridgeFixture) runScript(t *testing.T, input string) (string, error) {
	t.Helper()
	cmd := exec.Command("sh", filepath.Join(f.dataDir, scriptFile))
	cmd.Stdin = strings.NewReader(input)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	return out.String(), err
}

// scriptPath is where the bridge script lives, quoted as the settings file records it.
func (f bridgeFixture) scriptPath() string {
	return shellQuote(filepath.Join(f.dataDir, scriptFile))
}

func TestShellQuote(t *testing.T) {
	if got := shellQuote("/a b/c"); got != "'/a b/c'" {
		t.Errorf("got %s", got)
	}
	if got := shellQuote("it's"); got != `'it'\''s'` {
		t.Errorf("got %s", got)
	}
}

func TestPreviewShowsExactChangeAndWritesNothing(t *testing.T) {
	f := newBridgeFixture(t)
	f.writeSettings(t, `{"model":"opus","statusLine":{"type":"command","command":"my-status --flag","padding":2}}`)
	before := f.settingsMap(t)

	preview, err := f.svc.PreviewBridge()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(preview.Before, `"command": "my-status --flag"`) {
		t.Errorf("before = %s", preview.Before)
	}
	wantAfter := "{\n  \"type\": \"command\",\n  \"command\": " + jsonOf(t, f.scriptPath()) + ",\n  \"padding\": 2\n}"
	if preview.After != wantAfter {
		t.Errorf("after = %s\nwant  %s", preview.After, wantAfter)
	}
	if !strings.Contains(preview.ScriptContent, "sh -c 'my-status --flag'") {
		t.Errorf("script does not run the original command:\n%s", preview.ScriptContent)
	}
	if got := f.settingsMap(t); !reflect.DeepEqual(got, before) {
		t.Fatal("preview changed the settings file")
	}
	if entries, _ := os.ReadDir(f.dataDir); len(entries) != 0 {
		t.Fatal("preview created files")
	}
}

func TestPreviewWithoutStatusLine(t *testing.T) {
	f := newBridgeFixture(t)
	f.writeSettings(t, `{"model":"opus"}`)
	preview, err := f.svc.PreviewBridge()
	if err != nil {
		t.Fatal(err)
	}
	if preview.Before != "（未设置）" {
		t.Errorf("before = %q", preview.Before)
	}
}

func TestInstallBacksUpKeepsOtherSettingsAndTheOriginalStillShows(t *testing.T) {
	f := newBridgeFixture(t)
	original := `{
  "model": "opus",
  "permissions": {
    "allow": [
      "x"
    ]
  },
  "statusLine": {
    "type": "command",
    "command": "tr a-z A-Z; echo \" it's\"",
    "padding": 2
  }
}`
	f.writeSettings(t, original)

	now := testNow
	backup, err := f.svc.InstallBridge(now)
	if err != nil {
		t.Fatal(err)
	}
	if backup == nil || *backup != f.settings+".studypal-backup-2026-11-10T04-00-00-000Z" {
		t.Fatalf("backup = %v", backup)
	}
	if data, _ := os.ReadFile(*backup); string(data) != original {
		t.Fatal("backup is not a copy of the original settings")
	}
	report, err := f.svc.Read(now)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Claude.Bridge.Installed {
		t.Fatal("bridge not reported as installed")
	}
	settings := f.settingsMap(t)
	if settings["model"] != "opus" || !reflect.DeepEqual(settings["permissions"], map[string]any{"allow": []any{"x"}}) {
		t.Fatalf("other settings changed: %v", settings)
	}
	statusLine := settings["statusLine"].(map[string]any)
	if statusLine["type"] != "command" || statusLine["padding"] != 2.0 || statusLine["command"] != f.scriptPath() {
		t.Fatalf("statusLine = %v", statusLine)
	}

	if _, err := f.svc.InstallBridge(now); !isConflict(err, "已经启用了") {
		t.Fatalf("second install: %v", err)
	}

	// Claude Code pipes JSON in; the original command still gets it and its output is shown.
	input := `{"cwd":"/somewhere","rate_limits":{"five_hour":{"used_percentage":23.5,"resets_at":4102444800},"seven_day":{"used_percentage":41.2,"resets_at":4102444800}}}`
	out, err := f.runScript(t, input)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.ToUpper(input) + " it's\n"; out != want {
		t.Fatalf("script output = %q, want %q", out, want)
	}
	captured := filepath.Join(f.dataDir, captureFile)
	if data, _ := os.ReadFile(captured); string(data) != input {
		t.Fatal("captured data differs from what Claude Code sent")
	}
	info, err := os.Stat(captured)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("capture mode = %v, want readable only by the user", info.Mode().Perm())
	}
	report, err = f.svc.Read(now)
	if err != nil {
		t.Fatal(err)
	}
	if report.Claude.Limits == nil || report.Claude.Limits.FiveHour.UsedPercent != 23.5 || report.Claude.Limits.SevenDay.UsedPercent != 41.2 {
		t.Fatalf("limits = %+v", report.Claude.Limits)
	}
}

func TestUninstallRestoresExactlyAndRemovesFiles(t *testing.T) {
	f := newBridgeFixture(t)
	original := map[string]any{
		"model":      "opus",
		"statusLine": map[string]any{"type": "command", "command": "my-status", "padding": 2.0},
	}
	f.writeSettings(t, `{"model":"opus","statusLine":{"type":"command","command":"my-status","padding":2}}`)
	if _, err := f.svc.InstallBridge(testNow); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.UninstallBridge(); err != nil {
		t.Fatal(err)
	}
	if got := f.settingsMap(t); !reflect.DeepEqual(got, original) {
		t.Fatalf("settings = %v, want %v", got, original)
	}
	if entries, _ := os.ReadDir(f.dataDir); len(entries) != 0 {
		t.Fatalf("files left behind: %v", entries)
	}
	report, err := f.svc.Read(testNow)
	if err != nil {
		t.Fatal(err)
	}
	if report.Claude.Limits != nil || report.Claude.Bridge.Installed {
		t.Fatalf("after uninstall: %+v", report.Claude)
	}
}

func TestWithoutStatusLineBeforeTheScriptPrintsNothing(t *testing.T) {
	f := newBridgeFixture(t)
	f.writeSettings(t, `{"model":"opus"}`)
	if _, err := f.svc.InstallBridge(testNow); err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join(f.dataDir, scriptFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(script), "sh -c") {
		t.Fatal("script runs a command although there was none before")
	}
	out, err := f.runScript(t, `{"rate_limits":{}}`)
	if err != nil || out != "" {
		t.Fatalf("script output = %q, %v", out, err)
	}
	report, err := f.svc.Read(testNow)
	if err != nil {
		t.Fatal(err)
	}
	if report.Claude.Limits != nil {
		t.Fatal("limits reported without usable windows")
	}
	if err := f.svc.UninstallBridge(); err != nil {
		t.Fatal(err)
	}
	if got := f.settingsMap(t); !reflect.DeepEqual(got, map[string]any{"model": "opus"}) {
		t.Fatalf("settings = %v", got)
	}
}

func TestChangedStatusLineIsLeftAloneOnUninstall(t *testing.T) {
	f := newBridgeFixture(t)
	f.writeSettings(t, `{"statusLine":{"type":"command","command":"old"}}`)
	if _, err := f.svc.InstallBridge(testNow); err != nil {
		t.Fatal(err)
	}
	f.writeSettings(t, `{"statusLine":{"type":"command","command":"user-picked-something-else"}}`)
	report, err := f.svc.Read(testNow)
	if err != nil {
		t.Fatal(err)
	}
	if report.Claude.Bridge.Installed {
		t.Fatal("bridge still reported as installed")
	}
	if err := f.svc.UninstallBridge(); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"statusLine": map[string]any{"type": "command", "command": "user-picked-something-else"}}
	if got := f.settingsMap(t); !reflect.DeepEqual(got, want) {
		t.Fatalf("settings = %v", got)
	}
}

func TestCreatesSettingsWithoutBackup(t *testing.T) {
	f := newBridgeFixture(t)
	backup, err := f.svc.InstallBridge(testNow)
	if err != nil {
		t.Fatal(err)
	}
	if backup != nil {
		t.Fatalf("backup = %s, want none", *backup)
	}
	if got := f.settingsMap(t)["statusLine"].(map[string]any)["type"]; got != "command" {
		t.Fatalf("statusLine type = %v", got)
	}
}

func TestRefusesSettingsThatAreNotAnObject(t *testing.T) {
	f := newBridgeFixture(t)
	f.writeSettings(t, "[1, 2]")
	if _, err := f.svc.InstallBridge(testNow); err == nil || !strings.Contains(err.Error(), "不是一个 JSON 对象") {
		t.Fatalf("install: %v", err)
	}
	if data, _ := os.ReadFile(f.settings); string(data) != "[1, 2]" {
		t.Fatal("settings file was touched")
	}
	if _, err := f.svc.Read(testNow); err == nil {
		t.Fatal("read accepted settings that are not an object")
	}
}

func TestRefusesInvalidSettings(t *testing.T) {
	f := newBridgeFixture(t)
	f.writeSettings(t, `{"model": `)
	if _, err := f.svc.InstallBridge(testNow); err == nil {
		t.Fatal("install accepted invalid JSON")
	}
	if entries, _ := os.ReadDir(f.dataDir); len(entries) != 0 {
		t.Fatal("install wrote files before refusing")
	}
}

func TestRefusesStatusLineThatIsNotAnObject(t *testing.T) {
	f := newBridgeFixture(t)
	f.writeSettings(t, `{"statusLine":"my-status"}`)
	if _, err := f.svc.PreviewBridge(); err == nil {
		t.Fatal("preview accepted a status line that is a string")
	}
	if _, err := f.svc.InstallBridge(testNow); err == nil {
		t.Fatal("install accepted a status line that is a string")
	}
}

func TestKeepsKeyOrderAndNumberText(t *testing.T) {
	f := newBridgeFixture(t)
	f.writeSettings(t, `{"zeta":1.50,"statusLine":{"padding":2,"command":"my-status","type":"command"},"alpha":1e3,"nested":{"b":[1,2.0],"a":null}}`)
	if _, err := f.svc.InstallBridge(testNow); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(f.settings)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	order := []string{`"zeta": 1.50`, `"statusLine": {`, `"padding": 2`, `"type": "command"`, `"alpha": 1e3`, `"nested": {`, `"b": [`, `2.0`}
	last := -1
	for _, part := range order {
		at := strings.Index(text, part)
		if at < 0 || at < last {
			t.Fatalf("%s not found in order in:\n%s", part, text)
		}
		last = at
	}
	if !strings.HasSuffix(text, "}\n") {
		t.Fatal("settings file does not end with a newline")
	}
}

func TestRecognisesAndRemovesBridgeInstalledByOldApp(t *testing.T) {
	f := newBridgeFixture(t)
	// What the old app left behind: the script, its record, and the setting
	// pointing at the script.
	if err := os.MkdirAll(f.dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeText(t, filepath.Join(f.dataDir, scriptFile), "#!/bin/sh\n")
	writeText(t, filepath.Join(f.dataDir, recordFile), "{\n  \"statusLine\": {\n    \"type\": \"command\",\n    \"command\": \"my-status\"\n  }\n}")
	f.writeSettings(t, "{\n  \"model\": \"opus\",\n  \"statusLine\": {\n    \"type\": \"command\",\n    \"command\": "+jsonOf(t, f.scriptPath())+"\n  }\n}\n")

	report, err := f.svc.Read(testNow)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Claude.Bridge.Installed {
		t.Fatal("bridge from the old app not recognised")
	}
	if err := f.svc.UninstallBridge(); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"model": "opus", "statusLine": map[string]any{"type": "command", "command": "my-status"}}
	if got := f.settingsMap(t); !reflect.DeepEqual(got, want) {
		t.Fatalf("settings = %v", got)
	}
	if entries, _ := os.ReadDir(f.dataDir); len(entries) != 0 {
		t.Fatalf("files left behind: %v", entries)
	}
}

func TestSymlinkedSettingsKeepsTheLink(t *testing.T) {
	f := newBridgeFixture(t)
	target := filepath.Join(t.TempDir(), "settings.json")
	writeText(t, target, `{"model":"opus"}`)
	if err := os.MkdirAll(filepath.Dir(f.settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, f.settings); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.InstallBridge(testNow); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(f.settings)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("settings link was replaced by a file")
	}
	if data, _ := os.ReadFile(target); !strings.Contains(string(data), "statusLine") {
		t.Fatal("the file the link points to was not updated")
	}
}

func TestScriptMatchesTheOldApp(t *testing.T) {
	f := newBridgeFixture(t)
	f.writeSettings(t, `{"statusLine":{"type":"command","command":"my-status --flag"}}`)
	preview, err := f.svc.PreviewBridge()
	if err != nil {
		t.Fatal(err)
	}
	if preview.ScriptContent != bridgeScriptFromOldApp(f.dataDir) {
		t.Fatalf("script differs from the old app:\n%s", preview.ScriptContent)
	}
}

func TestPreviewWithUnquotedCommandRefused(t *testing.T) {
	f := newBridgeFixture(t)
	f.writeSettings(t, `{"statusLine":{"type":"command","command":5}}`)
	if _, err := f.svc.PreviewBridge(); !errors.Is(err, errCommandNotString) {
		t.Fatalf("err = %v", err)
	}
}

// bridgeScriptFromOldApp is the script the TypeScript app writes for a data
// folder and the command "my-status --flag", generated by the TypeScript version.
func bridgeScriptFromOldApp(dataDir string) string {
	capture := filepath.Join(dataDir, captureFile)
	return "#!/bin/sh\n" +
		"# Installed by studyPal. Saves a copy of the status line data Claude Code\n" +
		"# provides (studyPal reads the rate-limit figures from it), then runs the\n" +
		"# status line command that was configured before, unchanged.\n" +
		"input=$(cat)\n" +
		"(umask 077; printf '%s' \"$input\" > " + shellQuote(capture+".tmp") + ") 2>/dev/null && mv -f " + shellQuote(capture+".tmp") + " " + shellQuote(capture) + " 2>/dev/null\n" +
		"printf '%s' \"$input\" | sh -c 'my-status --flag'\n"
}
