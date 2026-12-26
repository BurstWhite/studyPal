// Package syscal mirrors studyPal's schedule into the system calendar.
// Reminders are alarms on those entries, so macOS and iOS deliver them whether
// or not studyPal is running.
//
// Each push sends only what changed since the last one: calendar_links
// remembers, per item, the system event it became and a hash of what was sent.
package syscal

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/host"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
	"github.com/BurstWhite/studyPal/core/internal/schedule"
)

// deadlineEntry is how long before the due time a deadline's entry starts.
const deadlineEntry = 30 * time.Minute

const (
	idKey      = "system_calendar_id"
	enabledKey = "system_calendar_enabled"
	lastKey    = "system_calendar_last"
)

// Runner applies a request to the system calendar.
type Runner func(context.Context, host.CalendarRequest) (host.CalendarResponse, error)

// Result is the outcome of a push.
type Result struct {
	OK bool `json:"ok"`
	// Total is the number of items now mirrored.
	Total   *int   `json:"total,omitempty"`
	Written *int   `json:"written,omitempty"`
	Removed *int   `json:"removed,omitempty"`
	Message string `json:"message,omitempty"`
}

func done(total, written, removed int) Result {
	return Result{OK: true, Total: &total, Written: &written, Removed: &removed}
}

// Last is the latest push and when it happened.
type Last struct {
	Result
	At string `json:"at"`
}

// Status is what the settings page shows.
type Status struct {
	Enabled bool `json:"enabled"`
	// HasCalendar is true when studyPal has a calendar of its own.
	HasCalendar bool  `json:"hasCalendar"`
	Last        *Last `json:"last"`
}

// Service pushes one database into the system calendar.
type Service struct {
	conn *sql.DB
	run  Runner

	pushing sync.Mutex // one push or clear at a time
	mu      sync.Mutex
	timer   *time.Timer
}

// New creates the service.
func New(conn *sql.DB, run Runner) *Service { return &Service{conn: conn, run: run} }

func instant(text string) (string, error) {
	at, err := clock.Parse(text)
	return clock.Seconds(at), err
}

// BuildItems is everything the system calendar should show.
func BuildItems(q db.Q) ([]host.CalendarItem, error) {
	events, err := db.All(q, func(scan func(...any) error) (item host.CalendarItem, err error) {
		var id int64
		var source string
		var sourceID, rrule, reminders *string
		if err = scan(&id, &source, &sourceID, &item.Title, &item.Location, &item.Notes,
			&item.Start, &item.End, &item.AllDay, &rrule, &reminders); err != nil {
			return item, err
		}
		// Synced rows are re-created on every sync and get new row ids, so
		// they are identified by what they are in the source system instead.
		item.Key = fmt.Sprintf("event-%d", id)
		if sourceID != nil && *sourceID != "" {
			item.Key = source + ":" + *sourceID
		}
		if item.AllDay {
			// All-day events keep the local date they were entered with.
			item.Start, item.End = item.Start[:10], item.End[:10]
		} else {
			if item.Start, err = instant(item.Start); err != nil {
				return item, err
			}
			if item.End, err = instant(item.End); err != nil {
				return item, err
			}
		}
		var builtin []int
		if source == "exam" {
			builtin = schedule.ExamReminders
		}
		item.Alarms = schedule.EffectiveReminders(builtin, reminders)
		if rrule != nil && *rrule != "" {
			rule, err := schedule.ParseRule(*rrule)
			if err != nil {
				return item, err
			}
			item.Rule = &host.CalendarRule{Freq: rule.Freq, Interval: rule.Interval, Count: rule.Count}
			if !rule.Until.IsZero() {
				item.Rule.Until = clock.Seconds(rule.Until)
			}
		}
		return item, nil
	}, `SELECT id, source, source_id, title, location, notes, starts_at, ends_at, all_day, rrule, reminders
		FROM events ORDER BY id`)
	if err != nil {
		return nil, err
	}

	deadlines, err := db.All(q, func(scan func(...any) error) (item host.CalendarItem, err error) {
		var id int64
		var dueAt string
		var reminders *string
		if err = scan(&id, &item.Notes, &item.Title, &dueAt, &item.URL, &reminders); err != nil {
			return item, err
		}
		due, err := clock.Parse(dueAt)
		if err != nil {
			return item, err
		}
		item.Key, item.Title = fmt.Sprintf("assignment-%d", id), "截止："+item.Title
		item.Start, item.End = clock.Seconds(due.Add(-deadlineEntry)), clock.Seconds(due)
		// Alarms count back from the entry's start, reminders from the due time.
		item.Alarms = schedule.EffectiveReminders(schedule.AssignmentReminders, reminders)
		for i := range item.Alarms {
			item.Alarms[i] -= int(deadlineEntry.Minutes())
		}
		return item, nil
	}, `SELECT id, course, title, due_at, url, reminders FROM assignments
		WHERE status = 'open' AND due_at IS NOT NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}

	blocks, err := db.All(q, func(scan func(...any) error) (item host.CalendarItem, err error) {
		var id int64
		var reminders *string
		if err = scan(&id, &item.Title, &item.Start, &item.End, &reminders); err != nil {
			return item, err
		}
		item.Key = fmt.Sprintf("block-%d", id)
		if item.Start, err = instant(item.Start); err != nil {
			return item, err
		}
		item.End, err = instant(item.End)
		item.Alarms = schedule.EffectiveReminders(nil, reminders)
		return item, err
	}, "SELECT id, title, starts_at, ends_at, reminders FROM study_blocks WHERE done = 0 ORDER BY id")
	if err != nil {
		return nil, err
	}
	return slices.Concat(events, deadlines, blocks), nil
}

func hash(item host.CalendarItem) string {
	sum := sha1.Sum([]byte(jsonx.String(item)))
	return hex.EncodeToString(sum[:])
}

func failure(response host.CalendarResponse) Result {
	message := response.Error
	switch {
	case response.Code == "denied":
		message = "没有日历访问权限。请在系统设置的「隐私与安全性 → 日历」里允许 studyPal 完全访问。"
	case message == "":
		message = "写入系统日历失败"
	}
	return Result{Message: message}
}

type link struct{ key, eventID, hash string }

func (s *Service) links() ([]link, error) {
	return db.All(s.conn, func(scan func(...any) error) (l link, err error) {
		err = scan(&l.key, &l.eventID, &l.hash)
		return l, err
	}, "SELECT key, event_id, hash FROM calendar_links")
}

func (s *Service) calendarID() (*string, error) {
	id, found, err := db.Setting[string](s.conn, idKey)
	if err != nil || !found {
		return nil, err
	}
	return &id, nil
}

// forgetMissing checks that everything recorded as written is still in the
// system calendar, and forgets what is not so the next push writes it again.
// Without this, events deleted in the Calendar app would never come back: an
// ordinary push only sends what changed in studyPal. A nil result means go on.
func (s *Service) forgetMissing(ctx context.Context) (*Result, error) {
	links, err := s.links()
	if err != nil {
		return nil, err
	}
	calendarID, err := s.calendarID()
	if err != nil || len(links) == 0 || calendarID == nil {
		return nil, err
	}
	request := host.CalendarRequest{CalendarID: calendarID, Upserts: []host.CalendarUpsert{}, Deletes: []string{}}
	for _, l := range links {
		request.Verify = append(request.Verify, l.eventID)
	}
	response, err := s.run(ctx, request)
	if err != nil {
		return nil, err
	}
	if !response.OK {
		result := failure(response)
		return &result, nil
	}
	return nil, db.Tx(s.conn, func(tx db.Q) error {
		if response.CalendarID != "" {
			if err := db.SetSetting(tx, idKey, response.CalendarID); err != nil {
				return err
			}
		}
		if response.CalendarRecreated {
			// The whole calendar is gone; every item has to be written again.
			_, err := tx.Exec("DELETE FROM calendar_links")
			return err
		}
		for _, id := range response.Missing {
			if _, err := tx.Exec("DELETE FROM calendar_links WHERE event_id = ?", id); err != nil {
				return err
			}
		}
		return nil
	})
}

// push brings the system calendar in line with the database.
func (s *Service) push(ctx context.Context, verify, retried bool) (Result, error) {
	if verify {
		if failed, err := s.forgetMissing(ctx); err != nil {
			return Result{}, err
		} else if failed != nil {
			return *failed, nil
		}
	}
	items, err := BuildItems(s.conn)
	if err != nil {
		return Result{}, err
	}
	links, err := s.links()
	if err != nil {
		return Result{}, err
	}
	known := map[string]link{}
	for _, l := range links {
		known[l.key] = l
	}

	request := host.CalendarRequest{Upserts: []host.CalendarUpsert{}, Deletes: []string{}}
	hashes := map[string]string{}
	for _, item := range items {
		hashes[item.Key] = hash(item)
		l, linked := known[item.Key]
		if linked && l.hash == hashes[item.Key] {
			continue
		}
		upsert := host.CalendarUpsert{CalendarItem: item}
		if linked {
			upsert.EventID = &l.eventID
		}
		request.Upserts = append(request.Upserts, upsert)
	}
	var stale []string
	for _, l := range links {
		if _, wanted := hashes[l.key]; !wanted {
			stale = append(stale, l.key)
			request.Deletes = append(request.Deletes, l.eventID)
		}
	}
	if len(request.Upserts) == 0 && len(stale) == 0 {
		return done(len(items), 0, 0), nil
	}

	if request.CalendarID, err = s.calendarID(); err != nil {
		return Result{}, err
	}
	response, err := s.run(ctx, request)
	if err != nil {
		return Result{}, err
	}
	if !response.OK {
		return failure(response), nil
	}
	if response.CalendarID != "" {
		if err := db.SetSetting(s.conn, idKey, response.CalendarID); err != nil {
			return Result{}, err
		}
	}
	if response.CalendarRecreated {
		// The calendar was deleted outside studyPal; start over in the new one.
		if _, err := s.conn.Exec("DELETE FROM calendar_links"); err != nil {
			return Result{}, err
		}
		if retried {
			return Result{Message: "系统日历被反复删除，无法写入"}, nil
		}
		return s.push(ctx, false, true)
	}

	written := 0
	err = db.Tx(s.conn, func(tx db.Q) error {
		for _, item := range request.Upserts {
			eventID := response.EventIDs[item.Key]
			// An item the system did not confirm stays unlinked and is retried.
			if eventID == "" {
				continue
			}
			if _, err := tx.Exec(`INSERT INTO calendar_links (key, event_id, hash) VALUES (?, ?, ?)
				ON CONFLICT (key) DO UPDATE SET event_id = excluded.event_id, hash = excluded.hash`,
				item.Key, eventID, hashes[item.Key]); err != nil {
				return err
			}
			written++
		}
		for _, key := range stale {
			if _, err := tx.Exec("DELETE FROM calendar_links WHERE key = ?", key); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	if missed := len(request.Upserts) - written; missed > 0 {
		return Result{Message: fmt.Sprintf("有 %d 项没有写入系统日历", missed)}, nil
	}
	return done(len(items), written, len(stale)), nil
}

// Push pushes now (after any push already running) and records the outcome.
// verify also checks that earlier writes are still there.
func (s *Service) Push(ctx context.Context, verify bool) error {
	s.pushing.Lock()
	defer s.pushing.Unlock()
	result, err := s.push(ctx, verify, false)
	if err != nil {
		result = Result{Message: err.Error()}
	}
	return db.SetSetting(s.conn, lastKey, Last{result, clock.ISO(time.Now())})
}

// Clear deletes the studyPal calendar from the system, with everything in it,
// and switches mirroring off so it is not immediately written back.
func (s *Service) Clear(ctx context.Context) (Result, error) {
	s.pushing.Lock()
	defer s.pushing.Unlock()
	calendarID, err := s.calendarID()
	if err != nil {
		return Result{}, err
	}
	// Only the calendar studyPal created is ever deleted, found by its
	// identifier and never by its name.
	if calendarID != nil {
		response, err := s.run(ctx, host.CalendarRequest{
			CalendarID: calendarID, Upserts: []host.CalendarUpsert{}, Deletes: []string{}, Clear: true,
		})
		if err != nil {
			return Result{}, err
		}
		if !response.OK {
			return failure(response), nil
		}
	}
	err = db.Tx(s.conn, func(tx db.Q) error {
		if _, err := tx.Exec("DELETE FROM calendar_links"); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM settings WHERE key IN (?, ?)", idKey, lastKey); err != nil {
			return err
		}
		return db.SetSetting(tx, enabledKey, false)
	})
	return done(0, 0, 0), err
}

// SetEnabled switches mirroring on or off.
func (s *Service) SetEnabled(enabled bool) error { return db.SetSetting(s.conn, enabledKey, enabled) }

// Enabled reports whether mirroring is on.
func Enabled(q db.Q) (bool, error) {
	enabled, _, err := db.Setting[bool](q, enabledKey)
	return enabled, err
}

// Status reads the current state.
func (s *Service) Status() (status Status, err error) {
	if status.Enabled, err = Enabled(s.conn); err != nil {
		return status, err
	}
	if _, status.HasCalendar, err = db.Setting[string](s.conn, idKey); err != nil {
		return status, err
	}
	last, found, err := db.Setting[Last](s.conn, lastKey)
	if found {
		status.Last = &last
	}
	return status, err
}

// Changed is called after any change to events, assignments or study blocks.
// It pushes shortly afterwards when mirroring is on; bursts share one push.
func (s *Service) Changed() {
	if enabled, err := Enabled(s.conn); err != nil || !enabled {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(time.Second, func() {
		if err := s.Push(context.Background(), false); err != nil {
			log.Printf("calendar push failed: %v", err)
		}
	})
}
