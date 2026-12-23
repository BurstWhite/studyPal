// Package schedule holds the user's own data: events, assignments, study
// blocks, their reminders, and what can be computed from them.
package schedule

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// Series is the stored event an occurrence belongs to, for editing.
type Series struct {
	StartsAt string  `json:"startsAt"`
	EndsAt   string  `json:"endsAt"`
	RRule    *string `json:"rrule"`
}

// Entry is one concrete occurrence of an event, as shown on the calendar.
type Entry struct {
	ID       int64   `json:"id"`
	Source   string  `json:"source"` // manual | zdbk | exam
	Title    string  `json:"title"`
	Location *string `json:"location"`
	Notes    *string `json:"notes"`
	Start    string  `json:"start"`
	End      string  `json:"end"`
	AllDay   bool    `json:"allDay"`
	Series   Series  `json:"series"`

	From time.Time `json:"-"`
	To   time.Time `json:"-"`
}

// EventInput is a validated event, ready to store.
type EventInput struct {
	Title, StartsAt, EndsAt string
	Location, Notes, RRule  *string
	AllDay                  bool
}

var isoWithOffset = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2}(\.\d+)?)?(Z|[+-]\d{2}:\d{2})$`)

func requireInstant(raw map[string]any, field string) (string, time.Time, error) {
	value, ok := raw[field].(string)
	if !ok || !isoWithOffset.MatchString(value) {
		return "", time.Time{}, fault.Bad("%s 必须是带时区的 ISO 8601 时间", field)
	}
	at, err := clock.Parse(value)
	if err != nil {
		return "", time.Time{}, fault.Bad("%s 不是有效时间", field)
	}
	return value, at, nil
}

func optionalText(raw map[string]any, field string) (*string, error) {
	value, present := raw[field]
	if !present || value == nil {
		return nil, nil
	}
	text, ok := value.(string)
	if !ok {
		return nil, fault.Bad("%s 必须是文本", field)
	}
	if text = strings.TrimSpace(text); text == "" {
		return nil, nil
	}
	return &text, nil
}

// ParseEventInput validates a request body for creating or replacing an event.
func ParseEventInput(raw map[string]any) (input EventInput, err error) {
	if raw == nil {
		return input, fault.Bad("请求内容必须是 JSON 对象")
	}
	title, err := optionalText(raw, "title")
	if err != nil {
		return input, err
	}
	if title == nil {
		return input, fault.Bad("标题不能为空")
	}
	input.Title = *title

	var start, end time.Time
	if input.StartsAt, start, err = requireInstant(raw, "startsAt"); err != nil {
		return input, err
	}
	if input.EndsAt, end, err = requireInstant(raw, "endsAt"); err != nil {
		return input, err
	}
	if !end.After(start) {
		return input, fault.Bad("结束时间必须晚于开始时间")
	}
	if input.RRule, err = optionalText(raw, "rrule"); err != nil {
		return input, err
	}
	if input.RRule != nil {
		if _, err := ParseRule(*input.RRule); err != nil {
			return input, fault.Bad("重复规则无效：%v", err)
		}
	}
	if input.Location, err = optionalText(raw, "location"); err != nil {
		return input, err
	}
	if input.Notes, err = optionalText(raw, "notes"); err != nil {
		return input, err
	}
	input.AllDay = raw["allDay"] == true
	return input, nil
}

// ListEntries returns the occurrences overlapping [from, to), sorted by start.
// The table is small (one row per class or manual event), so every row is
// expanded in memory instead of filtering in SQL, where stored offsets would
// not compare.
func ListEntries(q db.Q, from, to time.Time) ([]Entry, error) {
	rows, err := db.All(q, func(scan func(...any) error) (e Entry, err error) {
		err = scan(&e.ID, &e.Source, &e.Title, &e.Location, &e.Notes,
			&e.Series.StartsAt, &e.Series.EndsAt, &e.AllDay, &e.Series.RRule)
		return e, err
	}, "SELECT id, source, title, location, notes, starts_at, ends_at, all_day, rrule FROM events")
	if err != nil {
		return nil, err
	}
	entries := []Entry{}
	for _, row := range rows {
		start, err := clock.Parse(row.Series.StartsAt)
		if err != nil {
			return nil, err
		}
		end, err := clock.Parse(row.Series.EndsAt)
		if err != nil {
			return nil, err
		}
		occurrences, err := Expand(start, end, row.Series.RRule, from, to)
		if err != nil {
			return nil, err
		}
		for _, occurrence := range occurrences {
			entry := row
			entry.From, entry.To = occurrence.Start, occurrence.End
			entry.Start, entry.End = clock.ISO(entry.From), clock.ISO(entry.To)
			entries = append(entries, entry)
		}
	}
	sort.SliceStable(entries, func(a, b int) bool { return entries[a].Start < entries[b].Start })
	return entries, nil
}

// CreateEvent stores a manual event and returns its id.
func CreateEvent(q db.Q, in EventInput) (int64, error) {
	return db.Insert(q, `INSERT INTO events (source, title, location, notes, starts_at, ends_at, all_day, rrule)
		VALUES ('manual', ?, ?, ?, ?, ?, ?, ?)`,
		in.Title, in.Location, in.Notes, in.StartsAt, in.EndsAt, in.AllDay, in.RRule)
}

// writable refuses synced events: the next sync would overwrite the edit.
func writable(q db.Q, id int64) error {
	source, found, err := db.One(q, scanText, "SELECT source FROM events WHERE id = ?", id)
	switch {
	case err != nil:
		return err
	case !found:
		return fault.NotFound("日程不存在")
	case source != "manual":
		return fault.Conflict("同步来的日程不能在这里修改")
	}
	return nil
}

func scanText(scan func(...any) error) (text string, err error) {
	err = scan(&text)
	return text, err
}

// UpdateEvent replaces a manual event.
func UpdateEvent(q db.Q, id int64, in EventInput) error {
	if err := writable(q, id); err != nil {
		return err
	}
	_, err := q.Exec(`UPDATE events SET title = ?, location = ?, notes = ?, starts_at = ?, ends_at = ?,
		all_day = ?, rrule = ?, updated_at = datetime('now') WHERE id = ?`,
		in.Title, in.Location, in.Notes, in.StartsAt, in.EndsAt, in.AllDay, in.RRule, id)
	return err
}

// DeleteEvent removes a manual event.
func DeleteEvent(q db.Q, id int64) error {
	if err := writable(q, id); err != nil {
		return err
	}
	_, err := q.Exec("DELETE FROM events WHERE id = ?", id)
	return err
}

// EventCounts is how many events each clear scope would remove.
type EventCounts struct {
	Manual int `json:"manual"`
	Synced int `json:"synced"`
	All    int `json:"all"`
}

// CountEvents counts events by clear scope.
func CountEvents(q db.Q) (counts EventCounts, err error) {
	err = q.QueryRow("SELECT count(*), coalesce(sum(source = 'manual'), 0) FROM events").
		Scan(&counts.All, &counts.Manual)
	counts.Synced = counts.All - counts.Manual
	return counts, err
}

var clearScopes = map[string]string{
	"manual": "source = 'manual'",
	"synced": "source != 'manual'",
	"all":    "1",
}

// ClearEvents deletes events in bulk and returns how many were removed.
// Synced classes come back with the next sync.
func ClearEvents(q db.Q, scope string) (int64, error) {
	where, ok := clearScopes[scope]
	if !ok {
		return 0, fault.Bad("scope 必须是 manual、synced 或 all")
	}
	return db.Exec(q, "DELETE FROM events WHERE "+where)
}
