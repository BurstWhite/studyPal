package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
)

// The bridge. Claude Code hands its 5-hour and 7-day rate-limit figures only
// to the status line command. With the user's consent, studyPal points that
// setting at a small script which saves a copy of the data and then runs the
// command that was configured before, so the status line looks the same.
// Installing edits Claude Code's settings file, after a backup; it can be undone.

const (
	scriptFile  = "claude-statusline-bridge.sh"
	captureFile = "claude-statusline.json"
	// recordFile remembers the status line setting that was in place before.
	recordFile = "claude-statusline-original.json"
)

var (
	errSettingsNotObject   = errors.New("Claude Code 的 settings.json 不是一个 JSON 对象")
	errStatusLineNotObject = errors.New("Claude Code 的 statusLine 设置不是一个 JSON 对象")
	errCommandNotString    = errors.New("statusLine.command 不是字符串")
)

// BridgeStatus says whether the bridge is enabled.
type BridgeStatus struct {
	Installed    bool   `json:"installed"`
	SettingsPath string `json:"settingsPath"`
	// CurrentCommand is the status line command now configured, if any.
	CurrentCommand *string `json:"currentCommand"`
}

// Preview is what enabling the bridge would change, for the user to review.
type Preview struct {
	SettingsPath string `json:"settingsPath"`
	ScriptPath   string `json:"scriptPath"`
	CapturePath  string `json:"capturePath"`
	// Before and After are the statusLine setting as JSON text.
	Before        string `json:"before"`
	After         string `json:"after"`
	ScriptContent string `json:"scriptContent"`
}

// bridgePaths are the files the bridge reads and writes.
type bridgePaths struct {
	// settings is Claude Code's user settings file.
	settings string
	// dataDir holds the script, the captured data and the record.
	dataDir string
}

func (p bridgePaths) scriptPath() string  { return filepath.Join(p.dataDir, scriptFile) }
func (p bridgePaths) capturePath() string { return filepath.Join(p.dataDir, captureFile) }
func (p bridgePaths) recordPath() string  { return filepath.Join(p.dataDir, recordFile) }

// shellQuote quotes s as one word for a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// buildScript is the script Claude Code runs in place of the previous command.
// originalCommand is that command, or "" when there was none.
func buildScript(p bridgePaths, originalCommand string) string {
	// Written through a temporary file so a reader never sees half of it, and
	// readable only by the user: the data names the current project folder.
	tmp := shellQuote(p.capturePath() + ".tmp")
	lines := []string{
		"#!/bin/sh",
		"# Installed by studyPal. Saves a copy of the status line data Claude Code",
		"# provides (studyPal reads the rate-limit figures from it), then runs the",
		"# status line command that was configured before, unchanged.",
		"input=$(cat)",
		`(umask 077; printf '%s' "$input" > ` + tmp + `) 2>/dev/null && mv -f ` + tmp + ` ` + shellQuote(p.capturePath()) + ` 2>/dev/null`,
	}
	if originalCommand != "" {
		lines = append(lines, `printf '%s' "$input" | sh -c `+shellQuote(originalCommand))
	}
	return strings.Join(lines, "\n") + "\n"
}

// readSettings reads Claude Code's settings. A missing file is empty settings,
// and data is then nil, which is how callers know there is nothing to back up.
func readSettings(path string) (settings object, data []byte, err error) {
	data, err = os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	settings, err = parseObject(data)
	switch {
	case errors.Is(err, errNotObject):
		return nil, nil, errSettingsNotObject
	case err != nil:
		return nil, nil, fmt.Errorf("Claude Code 的 settings.json 不是有效的 JSON: %w", err)
	}
	return settings, data, nil
}

// statusLineCommand is the command in the status line setting, when it is a string.
func statusLineCommand(settings object) (string, bool) {
	raw, ok := settings.get("statusLine")
	if !ok {
		return "", false
	}
	fields, err := parseObject(raw)
	if err != nil {
		return "", false
	}
	command, ok := fields.get("command")
	if !ok {
		return "", false
	}
	var text string
	return text, json.Unmarshal(command, &text) == nil
}

// statusOf says whether the status line points at this bridge's script.
func statusOf(paths bridgePaths, settings object) BridgeStatus {
	status := BridgeStatus{SettingsPath: paths.settings}
	if command, ok := statusLineCommand(settings); ok {
		status.CurrentCommand = &command
	}
	status.Installed = status.CurrentCommand != nil && *status.CurrentCommand == shellQuote(paths.scriptPath())
	return status
}

// plan is what installing would write.
type plan struct {
	// original is the status line setting as it is now; nil when not set.
	original json.RawMessage
	// next is the status line setting that replaces it.
	next object
	// script is the bridge script.
	script string
}

// plan works out the change from the settings as they are now. The new status
// line keeps the user's own fields, such as padding, and replaces type and
// command.
func (p bridgePaths) plan(settings object) (plan, error) {
	original, set := settings.get("statusLine")
	var fields object
	command := ""
	if set && !isNull(original) {
		var err error
		if fields, err = parseObject(original); err != nil {
			return plan{}, errStatusLineNotObject
		}
		if raw, ok := fields.get("command"); ok && !isNull(raw) {
			if err := json.Unmarshal(raw, &command); err != nil {
				return plan{}, errCommandNotString
			}
		}
	}
	next := fields.
		set("type", json.RawMessage(jsonx.String("command"))).
		set("command", json.RawMessage(jsonx.String(shellQuote(p.scriptPath()))))
	return plan{original: original, next: next, script: buildScript(p, command)}, nil
}

// PreviewBridge describes what enabling the bridge would change. It writes nothing.
func (s *Service) PreviewBridge() (Preview, error) {
	paths := s.bridgePaths()
	settings, _, err := readSettings(paths.settings)
	if err != nil {
		return Preview{}, err
	}
	p, err := paths.plan(settings)
	if err != nil {
		return Preview{}, err
	}
	before := "（未设置）"
	if p.original != nil {
		text, err := indentJSON(p.original)
		if err != nil {
			return Preview{}, err
		}
		before = string(text)
	}
	after, err := indentJSON(p.next.encode())
	if err != nil {
		return Preview{}, err
	}
	return Preview{
		SettingsPath:  paths.settings,
		ScriptPath:    paths.scriptPath(),
		CapturePath:   paths.capturePath(),
		Before:        before,
		After:         string(after),
		ScriptContent: p.script,
	}, nil
}

// InstallBridge enables the bridge. It writes the script and its record, backs
// up Claude Code's settings file, and points the status line at the script. It
// returns the path of the backup, or nil when there was no settings file.
func (s *Service) InstallBridge(now time.Time) (*string, error) {
	s.bridgeMu.Lock()
	defer s.bridgeMu.Unlock()
	paths := s.bridgePaths()
	settings, data, err := readSettings(paths.settings)
	if err != nil {
		return nil, err
	}
	if statusOf(paths, settings).Installed {
		return nil, fault.Conflict("已经启用了")
	}
	p, err := paths.plan(settings)
	if err != nil {
		return nil, err
	}

	original := p.original
	if original == nil {
		original = json.RawMessage("null")
	}
	record, err := indentJSON(object{{key: "statusLine", value: original}}.encode())
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(paths.dataDir, 0o755); err != nil {
		return nil, err
	}
	if err := writeAtomic(paths.scriptPath(), []byte(p.script), 0o755); err != nil {
		return nil, err
	}
	if err := writeAtomic(paths.recordPath(), record, 0o644); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(paths.settings), 0o755); err != nil {
		return nil, err
	}

	var backup *string
	if data != nil {
		path := paths.settings + ".studypal-backup-" + strings.NewReplacer(":", "-", ".", "-").Replace(clock.ISO(now))
		info, err := os.Stat(paths.settings)
		if err != nil {
			return nil, err
		}
		if err := writeAtomic(path, data, info.Mode().Perm()); err != nil {
			return nil, err
		}
		backup = &path
	}
	if err := writeSettings(paths.settings, settings.set("statusLine", p.next.encode())); err != nil {
		return nil, err
	}
	return backup, nil
}

// UninstallBridge puts the previous status line setting back. If the user has
// since pointed the status line somewhere else, their setting is left alone.
// The bridge's files are removed either way.
func (s *Service) UninstallBridge() error {
	s.bridgeMu.Lock()
	defer s.bridgeMu.Unlock()
	paths := s.bridgePaths()
	settings, _, err := readSettings(paths.settings)
	if err != nil {
		return err
	}
	if statusOf(paths, settings).Installed {
		original, err := readRecord(paths.recordPath())
		if err != nil {
			return err
		}
		if truthy(original) {
			settings = settings.set("statusLine", original)
		} else {
			settings = settings.delete("statusLine")
		}
		if err := writeSettings(paths.settings, settings); err != nil {
			return err
		}
	}
	// A file that is already gone, or cannot be removed, does not stop the uninstall.
	for _, file := range []string{paths.scriptPath(), paths.capturePath(), paths.recordPath()} {
		_ = os.Remove(file)
	}
	return nil
}

// readRecord returns the status line setting saved by the install, or nil when none was saved.
func readRecord(path string) (json.RawMessage, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var record struct {
		StatusLine json.RawMessage `json:"statusLine"`
	}
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, err
	}
	return record.StatusLine, nil
}

// writeSettings saves Claude Code's settings. When settings.json is a symbolic
// link, the file it points to is written, so the link stays as it is.
func writeSettings(path string, settings object) error {
	out, err := indentJSON(settings.encode())
	if err != nil {
		return err
	}
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	return writeAtomic(target, append(out, '\n'), mode)
}

// writeAtomic replaces path with data. The data goes to a temporary file in the
// same folder first, so a reader sees either the old file or the new one.
func writeAtomic(path string, data []byte, mode fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(mode)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}

// readClaudeLimits returns the rate limits in the data the bridge last captured,
// if they are still current. It returns nil when nothing usable was captured.
func readClaudeLimits(now time.Time, paths bridgePaths) *Limits {
	info, err := os.Stat(paths.capturePath())
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(paths.capturePath())
	if err != nil {
		return nil
	}
	var captured struct {
		RateLimits map[string]json.RawMessage `json:"rate_limits"`
	}
	if json.Unmarshal(data, &captured) != nil {
		return nil // caught mid-write, or not JSON
	}
	return dropExpired(&Limits{
		FiveHour:   limitWindow(captured.RateLimits["five_hour"], "used_percentage"),
		SevenDay:   limitWindow(captured.RateLimits["seven_day"], "used_percentage"),
		CapturedAt: instant(info.ModTime()),
	}, now)
}
