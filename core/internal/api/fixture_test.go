package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/host"
)

// fakeHost records what the API asks of the app and answers from memory.
type fakeHost struct {
	mu        sync.Mutex
	secrets   map[string]string
	calendar  []host.CalendarRequest
	denied    bool
	opened    []string
	openError bool
}

func (h *fakeHost) Get(name string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.secrets[name], nil
}

func (h *fakeHost) Set(name, value string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.secrets[name] = value
	return nil
}

func (h *fakeHost) Delete(name string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.secrets, name)
	return nil
}

// Calendar writes every item as an event named after its key, or refuses
// everything when denied is set.
func (h *fakeHost) Calendar(_ context.Context, request host.CalendarRequest) (host.CalendarResponse, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calendar = append(h.calendar, request)
	if h.denied {
		return host.CalendarResponse{Code: "denied", Error: "no access"}, nil
	}
	ids := map[string]string{}
	for _, upsert := range request.Upserts {
		ids[upsert.Key] = "ev-" + upsert.Key
	}
	return host.CalendarResponse{OK: true, CalendarID: "cal-1", EventIDs: ids, Missing: []string{}}, nil
}

func (h *fakeHost) OpenURL(address string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.openError {
		return errors.New("no browser")
	}
	h.opened = append(h.opened, address)
	return nil
}

func (h *fakeHost) Proxy(string) string { return "" }

func (h *fakeHost) calls() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.calendar)
}

// fixture is an API on a temporary database. Tests seed rows through conn,
// a second connection to the same file.
type fixture struct {
	t       *testing.T
	handler http.Handler
	conn    *sql.DB
	host    *fakeHost
}

func newFixture(t *testing.T) *fixture { return start(t, Config{}) }

// newDesktop is a fixture with the routes only the Mac has. Claude Code's and
// Codex's folders are temporary ones: no test may touch the real ones.
func newDesktop(t *testing.T) *fixture {
	t.Setenv("STUDYPAL_CLAUDE_HOME", t.TempDir())
	t.Setenv("STUDYPAL_CODEX_HOME", t.TempDir())
	return start(t, Config{Desktop: true, SupportDir: t.TempDir()})
}

func start(t *testing.T, config Config) *fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "studypal.sqlite")
	h := &fakeHost{secrets: map[string]string{}}
	config.DatabasePath, config.Version, config.BuiltAt = path, "0.0.1", "2026-01-01T00:00:00Z"
	handler, err := New(config, h)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &fixture{t: t, handler: handler, conn: conn, host: h}
}

// do sends a request in-process and returns the response.
func (f *fixture) do(method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)
	return recorder
}

// expect checks the status and the exact JSON body.
func (f *fixture) expect(response *httptest.ResponseRecorder, status int, body string) {
	f.t.Helper()
	if response.Code != status {
		f.t.Fatalf("status %d, want %d; body %s", response.Code, status, response.Body)
	}
	if got := response.Body.String(); got != body {
		f.t.Fatalf("body\n%s\nwant\n%s", got, body)
	}
}

// expectError checks the status and the error message.
func (f *fixture) expectError(response *httptest.ResponseRecorder, status int, message string) {
	f.t.Helper()
	f.expect(response, status, `{"error":`+quote(message)+`}`)
}

// exec seeds rows directly.
func (f *fixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.conn.Exec(query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func quote(text string) string {
	data, _ := json.Marshal(text)
	return string(data)
}
