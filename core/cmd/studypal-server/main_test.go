package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLoopbackOnlyAcceptsItsOwnLoopbackNames(t *testing.T) {
	served := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	handler := loopbackOnly(served, 47823)

	cases := []struct {
		name, host, origin string
		want               int
	}{
		{"IPv4 name", "127.0.0.1:47823", "", http.StatusOK},
		{"localhost", "localhost:47823", "", http.StatusOK},
		{"IPv6 name", "[::1]:47823", "", http.StatusOK},
		{"same origin", "127.0.0.1:47823", "http://127.0.0.1:47823", http.StatusOK},
		{"another port", "127.0.0.1:1", "", http.StatusForbidden},
		{"no port", "127.0.0.1", "", http.StatusForbidden},
		{"DNS name rebinding", "evil.example:47823", "", http.StatusForbidden},
		{"other origin", "127.0.0.1:47823", "http://localhost:3000", http.StatusForbidden},
		{"opaque origin", "127.0.0.1:47823", "null", http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
			request.Host = c.host
			if c.origin != "" {
				request.Header.Set("Origin", c.origin)
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != c.want {
				t.Fatalf("status %d, want %d", recorder.Code, c.want)
			}
		})
	}
}

func TestDevHostKeepsSecretsInAPrivateFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secrets.json")
	h, err := newDevHost(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Set("zju-password", "secret"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("secrets file mode %o, want 600", mode)
	}

	reopened, err := newDevHost(path)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := reopened.Get("zju-password"); value != "secret" {
		t.Fatalf("after reopening: %q", value)
	}
	if err := reopened.Delete("zju-password"); err != nil {
		t.Fatal(err)
	}
	if value, _ := reopened.Get("zju-password"); value != "" {
		t.Fatalf("after delete: %q", value)
	}
}
