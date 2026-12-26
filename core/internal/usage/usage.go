// Package usage reads Claude Code and Codex token use and rate limits from the
// session logs they keep on this machine, and manages the optional Claude Code
// status line bridge that makes Claude Code's rate limits available to studyPal.
// Nothing here talks to a network.
package usage

import (
	"path/filepath"
	"sync"
	"time"
)

// Service reads usage and manages the status line bridge.
type Service struct {
	dataDir    string
	claudeHome string
	codexHome  string

	claudeFiles fileCache[map[string]sample]
	codexFiles  fileCache[codexLog]

	// bridgeMu keeps an install and an uninstall from interleaving.
	bridgeMu sync.Mutex
}

// New returns a Service. dataDir holds the bridge script, the data it captures
// and its record; claudeHome and codexHome are where Claude Code and Codex
// keep their files.
func New(dataDir, claudeHome, codexHome string) *Service {
	return &Service{dataDir: dataDir, claudeHome: claudeHome, codexHome: codexHome}
}

// Report is what the usage page shows. Its JSON is the GET /api/usage response.
type Report struct {
	Claude ClaudeReport `json:"claude"`
	Codex  CodexReport  `json:"codex"`
}

// ClaudeReport is Claude Code's usage.
type ClaudeReport struct {
	// Found is false when Claude Code has left no logs on this machine.
	Found  bool         `json:"found"`
	Tokens TokenWindows `json:"tokens"`
	// Limits is nil until the bridge is enabled and has captured data.
	Limits *Limits      `json:"limits"`
	Bridge BridgeStatus `json:"bridge"`
}

// CodexReport is Codex's usage.
type CodexReport struct {
	Found  bool         `json:"found"`
	Tokens TokenWindows `json:"tokens"`
	Limits *Limits      `json:"limits"`
}

// Read reports the token use of both tools and the current limits.
func (s *Service) Read(now time.Time) (Report, error) {
	paths := s.bridgePaths()
	settings, _, err := readSettings(paths.settings)
	if err != nil {
		return Report{}, err
	}
	claudeFound, claudeTokens := s.readClaudeUsage(now)
	codexFound, codexTokens, codexLimits := s.readCodexUsage(now)
	return Report{
		Claude: ClaudeReport{
			Found:  claudeFound,
			Tokens: claudeTokens,
			Limits: readClaudeLimits(now, paths),
			Bridge: statusOf(paths, settings),
		},
		Codex: CodexReport{
			Found:  codexFound,
			Tokens: codexTokens,
			Limits: codexLimits,
		},
	}, nil
}

// bridgePaths are the files the bridge uses for this service.
func (s *Service) bridgePaths() bridgePaths {
	return bridgePaths{
		settings: filepath.Join(s.claudeHome, "settings.json"),
		dataDir:  s.dataDir,
	}
}
