// Package host is what studyPal's logic needs from the app it runs inside.
// The SwiftUI app provides it through the C bridge.
package host

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// Secrets keeps passwords and API keys in the system keychain.
type Secrets interface {
	// Get returns "" when nothing is stored under name.
	Get(name string) (string, error)
	Set(name, value string) error
	Delete(name string) error
}

// Host provides the system services.
type Host interface {
	Secrets
	// Calendar writes into the system calendar through EventKit.
	Calendar(ctx context.Context, request CalendarRequest) (CalendarResponse, error)
	// OpenURL shows a page in the user's browser.
	OpenURL(url string) error
	// Proxy returns the system's HTTP proxy for a URL, or "" for none.
	Proxy(url string) string
}

// CalendarRule is a recurrence rule in EventKit's terms.
type CalendarRule struct {
	Freq     string `json:"freq"`
	Interval int    `json:"interval"`
	Until    string `json:"until,omitempty"`
	Count    int    `json:"count,omitempty"`
}

// CalendarItem is one thing the system calendar should show. The field order
// is part of the change hash stored in calendar_links; do not reorder.
type CalendarItem struct {
	// Key is the item's stable identity across pushes, e.g. "event-12".
	Key   string `json:"key"`
	Title string `json:"title"`
	// Start and End are instants, or local dates (end exclusive) when AllDay.
	Start    string  `json:"start"`
	End      string  `json:"end"`
	AllDay   bool    `json:"allDay"`
	Location *string `json:"location"`
	Notes    *string `json:"notes"`
	URL      *string `json:"url"`
	// Alarms are minutes before the start.
	Alarms []int         `json:"alarms"`
	Rule   *CalendarRule `json:"rule"`
}

// CalendarUpsert is an item to write, with the event it became earlier.
type CalendarUpsert struct {
	CalendarItem
	EventID *string `json:"eventId"`
}

// CalendarRequest is one batch of changes to studyPal's own calendar.
type CalendarRequest struct {
	CalendarID *string          `json:"calendarId"`
	Upserts    []CalendarUpsert `json:"upserts"`
	// Deletes and Verify hold event identifiers.
	Deletes []string `json:"deletes"`
	Verify  []string `json:"verify"`
	// Clear deletes the whole studyPal calendar instead of writing to it.
	Clear bool `json:"clear"`
}

// CalendarResponse reports what became of a request.
type CalendarResponse struct {
	OK bool `json:"ok"`
	// Code is "denied", "invalid" or "failed" when not OK.
	Code       string `json:"code"`
	Error      string `json:"error"`
	CalendarID string `json:"calendarId"`
	// CalendarRecreated means the known calendar was gone and a new, empty
	// one was made; earlier event identifiers are void.
	CalendarRecreated bool              `json:"calendarRecreated"`
	EventIDs          map[string]string `json:"eventIds"`
	Missing           []string          `json:"missing"`
}

// Transport returns an HTTP transport that honours the system proxy, as
// native apps do.
func Transport(h Host) *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = func(request *http.Request) (*url.URL, error) {
		if proxy := h.Proxy(request.URL.String()); proxy != "" {
			return url.Parse(proxy)
		}
		return nil, nil
	}
	transport.TLSHandshakeTimeout = 10 * time.Second
	return transport
}
