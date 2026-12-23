// Package llm runs studyPal's chat assistant: the model providers the user
// configures, the models they offer, the conversations with them, and the
// tools that let a model read and change the schedule.
package llm

import (
	"database/sql"
	"net/http"
	"sync"

	"github.com/BurstWhite/studyPal/core/internal/host"
)

// Service runs the assistant. It is safe for concurrent use.
type Service struct {
	conn    *sql.DB
	secrets host.Secrets
	client  *http.Client
	// changed is called after a turn's tools changed the schedule.
	changed func()

	// mu guards the three fields below.
	mu        sync.Mutex
	running   map[int64]bool
	approvals map[string]*approval
	models    map[int64]*cachedList
}

// New returns the assistant. Every request to a provider goes through
// transport.
func New(conn *sql.DB, secrets host.Secrets, transport http.RoundTripper, changed func()) *Service {
	return &Service{
		conn:      conn,
		secrets:   secrets,
		client:    &http.Client{Transport: transport},
		changed:   changed,
		running:   map[int64]bool{},
		approvals: map[string]*approval{},
		models:    map[int64]*cachedList{},
	}
}

// unitLen is the length of s in UTF-16 code units, which is how the old code
// counted text.
func unitLen(s string) int {
	n := 0
	for _, r := range s {
		n += utf16Size(r)
	}
	return n
}

// firstUnits returns the longest prefix of s of at most n UTF-16 code units.
func firstUnits(s string, n int) string {
	units := 0
	for i, r := range s {
		if units+utf16Size(r) > n {
			return s[:i]
		}
		units += utf16Size(r)
	}
	return s
}

// utf16Size is how many code units r takes up.
func utf16Size(r rune) int {
	if r >= 0x10000 {
		return 2
	}
	return 1
}
