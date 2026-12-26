package api

import (
	"net/http"
	"testing"
)

func TestHealth(t *testing.T) {
	f := newFixture(t)
	f.expect(f.do(http.MethodGet, "/api/health", ""), http.StatusOK,
		`{"ok":true,"app":"studypal","builtAt":"2026-01-01T00:00:00Z","version":"0.0.1"}`)
}

func TestOverviewCountsOpenAndDone(t *testing.T) {
	f := newFixture(t)
	f.exec(`
		INSERT INTO events (title, starts_at, ends_at) VALUES ('a', '2026-11-10T09:00:00+08:00', '2026-11-10T10:00:00+08:00');
		INSERT INTO assignments (title, status) VALUES ('a', 'open'), ('b', 'done');
		INSERT INTO study_blocks (title, starts_at, ends_at, estimated_minutes, done) VALUES
			('x', '2026-11-10T09:00:00+08:00', '2026-11-10T10:00:00+08:00', 60, 1),
			('y', '2026-11-11T09:00:00+08:00', '2026-11-11T10:00:00+08:00', 60, 0);
		INSERT INTO providers (name, kind, base_url, model) VALUES ('p', 'anthropic', 'https://example.com', 'm');
	`)
	f.expect(f.do(http.MethodGet, "/api/overview", ""), http.StatusOK,
		`{"events":1,"openAssignments":1,"studyBlocks":2,"studyBlocksDone":1,"providers":1}`)
}

func TestUnknownPathsAndMethods(t *testing.T) {
	f := newFixture(t)
	f.expectError(f.do(http.MethodGet, "/api/nope", ""), http.StatusNotFound, "not found")
	f.expectError(f.do(http.MethodPost, "/api/health", ""), http.StatusMethodNotAllowed, "method not allowed")
	f.expectError(f.do(http.MethodGet, "/api/assignments/", ""), http.StatusNotFound, "not found")
}
