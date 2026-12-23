package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"sync"

	"github.com/BurstWhite/studyPal/core/internal/host"
)

// devHost stands in for the services the desktop app provides. Secrets are
// kept in a JSON file in the data directory, readable by the user only. That
// is for development with throwaway accounts; the app keeps real passwords in
// the keychain.
type devHost struct {
	mu      sync.Mutex
	path    string
	secrets map[string]string
}

// newDevHost loads the secrets file at path, if there is one.
func newDevHost(path string) (*devHost, error) {
	h := &devHost{path: path, secrets: map[string]string{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return h, nil
	}
	if err != nil {
		return nil, err
	}
	return h, json.Unmarshal(data, &h.secrets)
}

// save writes every secret back to the file. The caller holds mu.
func (h *devHost) save() error {
	data, err := json.Marshal(h.secrets)
	if err != nil {
		return err
	}
	return os.WriteFile(h.path, data, 0o600)
}

// Get returns "" when nothing is stored under name.
func (h *devHost) Get(name string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.secrets[name], nil
}

// Set stores a secret and writes the file.
func (h *devHost) Set(name, value string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.secrets[name] = value
	return h.save()
}

// Delete forgets a secret and writes the file.
func (h *devHost) Delete(name string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.secrets, name)
	return h.save()
}

// Calendar refuses every write: the development server has no calendar
// access, and the schedule is only mirrored by the desktop app.
func (h *devHost) Calendar(_ context.Context, _ host.CalendarRequest) (host.CalendarResponse, error) {
	return host.CalendarResponse{Code: "denied", Error: "开发服务器不能访问系统日历"}, nil
}

// OpenURL only logs the address: there is no browser to open it in.
func (h *devHost) OpenURL(address string) error {
	log.Printf("open %s (not opened: development server)", address)
	return nil
}

// Proxy returns no proxy, so requests go out directly.
func (h *devHost) Proxy(string) string { return "" }
