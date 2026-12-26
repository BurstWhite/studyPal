package zju

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/host"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
)

const (
	passwordSecret = "zju-password"
	usernameKey    = "zju_username"
	// detailsPerSync is how many assignments get their details in one sync.
	detailsPerSync = 20
)

// Part is the outcome of one part of a sync.
type Part struct {
	OK bool `json:"ok"`
	// Count is the number of items stored, when OK.
	Count   *int   `json:"count,omitempty"`
	Message string `json:"message,omitempty"`
}

func stored(count int) Part { return Part{OK: true, Count: &count} }
func failed(err error) Part { return Part{Message: Describe(err)} }

// Captcha is an image the user has to read out.
type Captcha struct {
	ImageDataURL string `json:"imageDataUrl"`
}

// Result is the outcome of a sync. The parts are independent: one failing
// does not discard the others.
type Result struct {
	Timetable   Part `json:"timetable"`
	Exams       Part `json:"exams"`
	Assignments Part `json:"assignments"`
	// Captcha is set when the timetable needs an answer to continue.
	Captcha *Captcha `json:"captcha,omitempty"`
}

// LogEntry is the latest attempt at one part.
type LogEntry struct {
	OK         bool    `json:"ok"`
	Message    *string `json:"message"`
	ItemCount  *int    `json:"itemCount"`
	FinishedAt string  `json:"finishedAt"`
}

// LastSync holds the latest attempt at each part.
type LastSync struct {
	Timetable   *LogEntry `json:"timetable"`
	Exams       *LogEntry `json:"exams"`
	Assignments *LogEntry `json:"assignments"`
}

// Account is what the settings page shows.
type Account struct {
	Username *string  `json:"username"`
	LastSync LastSync `json:"lastSync"`
}

// Service syncs the saved account into the database.
type Service struct {
	conn      *sql.DB
	secrets   host.Secrets
	transport http.RoundTripper
	now       func() time.Time

	mu      sync.Mutex
	running *run
	// awaiting is the session that was shown a captcha: an answer only works
	// on that same session.
	awaiting *Session
}

type run struct {
	done   chan struct{}
	result Result
	err    error
}

// New creates the service.
func New(conn *sql.DB, secrets host.Secrets, transport http.RoundTripper) *Service {
	return &Service{conn: conn, secrets: secrets, transport: transport, now: time.Now}
}

// Account reads the saved username and the latest sync results.
func (s *Service) Account() (account Account, err error) {
	username, found, err := db.Setting[string](s.conn, usernameKey)
	if err != nil {
		return account, err
	}
	if found {
		account.Username = &username
	}
	for source, entry := range map[string]**LogEntry{
		"zdbk": &account.LastSync.Timetable, "exam": &account.LastSync.Exams, "courses": &account.LastSync.Assignments,
	} {
		last, found, err := db.One(s.conn, func(scan func(...any) error) (e LogEntry, err error) {
			err = scan(&e.OK, &e.Message, &e.ItemCount, &e.FinishedAt)
			return e, err
		}, "SELECT ok, message, item_count, finished_at FROM sync_log WHERE source = ? ORDER BY id DESC LIMIT 1", source)
		if err != nil {
			return account, err
		}
		if found {
			*entry = &last
		}
	}
	return account, nil
}

// SaveAccount verifies the account by signing in, then stores it: the
// username in the settings table, the password only in the keychain.
func (s *Service) SaveAccount(username, password string) error {
	if username == "" || password == "" {
		return fault.Bad("请填写学号和密码")
	}
	if err := NewSession(s.transport).Login(username, password); err != nil {
		var rejected *LoginError
		switch {
		case errors.As(err, &rejected):
			return fault.Bad("%s", rejected.Message)
		case IsTimeout(err):
			return fault.With(http.StatusBadGateway, "连接统一身份认证超时，请检查网络")
		}
		return fault.With(http.StatusBadGateway, "无法连接统一身份认证：%s", Describe(err))
	}
	if err := s.secrets.Set(passwordSecret, password); err != nil {
		return err
	}
	return db.SetSetting(s.conn, usernameKey, username)
}

// RemoveAccount forgets the account; synced data stays.
func (s *Service) RemoveAccount() error {
	if err := s.secrets.Delete(passwordSecret); err != nil {
		return err
	}
	_, err := s.conn.Exec("DELETE FROM settings WHERE key = ?", usernameKey)
	return err
}

// Sync runs a sync with the saved account. Concurrent callers share the one
// already in flight.
func (s *Service) Sync(captcha string) (Result, error) {
	s.mu.Lock()
	current := s.running
	if current == nil {
		current = &run{done: make(chan struct{})}
		s.running = current
		go func() {
			current.result, current.err = s.syncSaved(captcha)
			s.mu.Lock()
			s.running = nil
			s.mu.Unlock()
			close(current.done)
		}()
	}
	s.mu.Unlock()
	<-current.done
	return current.result, current.err
}

func (s *Service) syncSaved(captcha string) (Result, error) {
	username, found, err := db.Setting[string](s.conn, usernameKey)
	if err != nil {
		return Result{}, err
	}
	password := ""
	if found {
		if password, err = s.secrets.Get(passwordSecret); err != nil {
			return Result{}, err
		}
	}
	if password == "" {
		return Result{}, fault.Bad("还没有保存浙大账号")
	}
	return s.sync(username, password, captcha), nil
}

func (s *Service) sync(username, password, captcha string) (result Result) {
	// Reuse the session that was shown the captcha; otherwise start clean.
	session := s.awaiting
	s.awaiting = nil
	resuming := captcha != "" && session != nil
	if !resuming {
		session = NewSession(s.transport)
	}
	started := time.Now()
	record := func(source string, part Part) {
		s.log(source, started, part)
		started = time.Now()
	}

	if !session.signedIn() {
		if err := session.Login(username, password); err != nil {
			part := failed(err)
			for _, source := range []string{"zdbk", "exam", "courses"} {
				record(source, part)
			}
			return Result{Timetable: part, Exams: part, Assignments: part}
		}
	}

	// Both the timetable and the exams need the academic-system session.
	var loginErr error
	if !resuming {
		loginErr = session.zdbkLogin()
	}
	if loginErr != nil {
		result.Timetable = failed(loginErr)
	} else if count, err := s.syncTimetable(session, captcha); err != nil {
		result.Timetable = failed(err)
		var needed *captchaRequired
		if errors.As(err, &needed) {
			s.awaiting = session
			result.Captcha = &Captcha{fmt.Sprintf("data:%s;base64,%s",
				needed.contentType, base64.StdEncoding.EncodeToString(needed.image))}
		}
	} else {
		result.Timetable = stored(count)
	}
	record("zdbk", result.Timetable)

	if loginErr != nil {
		result.Exams = failed(loginErr)
	} else if exams, err := session.fetchExams(); err != nil {
		result.Exams = failed(err)
	} else if err := storeExams(s.conn, exams); err != nil {
		result.Exams = failed(err)
	} else {
		result.Exams = stored(len(exams))
	}
	record("exam", result.Exams)

	if count, missing, err := s.syncTodos(session); err != nil {
		result.Assignments = failed(err)
	} else {
		result.Assignments = stored(count)
		if missing > 0 {
			result.Assignments.Message = fmt.Sprintf("有 %d 项的作业详情没有取到", missing)
		}
	}
	record("courses", result.Assignments)
	return result
}

func (s *Service) log(source string, started time.Time, part Part) {
	// A sync whose outcome cannot be recorded has still happened.
	_, _ = s.conn.Exec(`INSERT INTO sync_log (source, ok, message, item_count, started_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?)`, source, part.OK, nonEmpty(part.Message), part.Count,
		clock.ISO(started), clock.ISO(time.Now()))
}

type datedEvent struct {
	sourceID, title, startsAt, endsAt string
	location, notes                   *string
}

// buildClasses dates the classes of one term.
func buildClasses(term string, slots []slot, calendar *schoolCalendar) []datedEvent {
	index := map[string]int{}
	var classes []datedEvent
	for _, s := range calendar.joinAdjacent(slots) {
		for _, class := range calendar.expand(s) {
			event := datedEvent{
				sourceID: fmt.Sprintf("%s|%s|%s|%d", term, s.name, class.date, s.firstPeriod),
				title:    s.name, startsAt: class.startsAt, endsAt: class.endsAt, location: nonEmpty(s.location),
			}
			if s.teacher != "" {
				event.notes = nonEmpty("教师：" + s.teacher)
			}
			if at, known := index[event.sourceID]; known {
				classes[at] = event
				continue
			}
			index[event.sourceID] = len(classes)
			classes = append(classes, event)
		}
	}
	return classes
}

func (s *Service) syncTimetable(session *Session, captcha string) (int, error) {
	year := academicYear(s.now())
	var classes []datedEvent
	for _, term := range []string{"1", "2"} {
		termID := year + "-" + term
		calendar, err := fetchSchoolCalendar(s.transport, termID)
		if err != nil {
			return 0, err
		}
		// A term whose calendar is not published yet cannot be dated; skip it.
		if calendar == nil {
			continue
		}
		var slots []slot
		for _, season := range seasons[term] {
			found, err := session.fetchTimetable(year, season, captcha)
			if err != nil {
				return 0, err
			}
			slots = append(slots, found...)
		}
		classes = append(classes, buildClasses(termID, mergeSlots(slots), calendar)...)
	}
	return len(classes), replaceEvents(s.conn, "zdbk", classes)
}

func storeExams(conn *sql.DB, exams []exam) error {
	var events []datedEvent
	for _, e := range exams {
		event := datedEvent{sourceID: e.id, title: "期末考试：" + e.course,
			startsAt: e.startsAt, endsAt: e.endsAt, location: nonEmpty(e.location)}
		if e.midterm {
			event.title = "期中考试：" + e.course
		}
		if e.seat != "" {
			event.notes = nonEmpty("座位号：" + e.seat)
		}
		events = append(events, event)
	}
	return replaceEvents(conn, "exam", events)
}

// replaceEvents replaces every synced event of one source. Reminders the user
// had set on them survive, matched by source id.
func replaceEvents(conn *sql.DB, source string, events []datedEvent) error {
	return db.Tx(conn, func(tx db.Q) error {
		type kept struct{ sourceID, reminders string }
		rows, err := db.All(tx, func(scan func(...any) error) (k kept, err error) {
			err = scan(&k.sourceID, &k.reminders)
			return k, err
		}, "SELECT source_id, reminders FROM events WHERE source = ? AND reminders IS NOT NULL", source)
		if err != nil {
			return err
		}
		reminders := map[string]*string{}
		for _, row := range rows {
			reminders[row.sourceID] = &row.reminders
		}
		if _, err := tx.Exec("DELETE FROM events WHERE source = ?", source); err != nil {
			return err
		}
		for _, e := range events {
			if _, err := tx.Exec(`INSERT INTO events (source, source_id, title, location, notes, starts_at, ends_at, reminders)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				source, e.sourceID, e.title, e.location, e.notes, e.startsAt, e.endsAt, reminders[e.sourceID]); err != nil {
				return err
			}
		}
		return nil
	})
}

// storeTodos stores the current to-do list. Items already known keep their
// status. Open items that left the list were submitted or closed, so they are
// marked done.
func storeTodos(conn *sql.DB, todos []todo) error {
	return db.Tx(conn, func(tx db.Q) error {
		present := map[string]bool{}
		for _, t := range todos {
			present[t.id] = true
			if _, err := tx.Exec(`INSERT INTO assignments (source, source_id, course, title, due_at, kind, url)
				VALUES ('courses', ?, ?, ?, ?, ?, ?)
				ON CONFLICT (source, source_id) WHERE source_id IS NOT NULL DO UPDATE SET
					course = excluded.course, title = excluded.title, kind = excluded.kind, url = excluded.url,
					notified_48h = CASE WHEN due_at IS excluded.due_at THEN notified_48h ELSE 0 END,
					notified_24h = CASE WHEN due_at IS excluded.due_at THEN notified_24h ELSE 0 END,
					due_at = excluded.due_at, updated_at = datetime('now')`,
				t.id, t.course, t.title, t.dueAt, t.kind, t.url); err != nil {
				return err
			}
		}
		open, err := db.All(tx, scanSource, "SELECT id, source_id FROM assignments WHERE source = 'courses' AND status = 'open'")
		if err != nil {
			return err
		}
		for _, row := range open {
			if present[row.sourceID] {
				continue
			}
			if _, err := tx.Exec("UPDATE assignments SET status = 'done', updated_at = datetime('now') WHERE id = ?", row.id); err != nil {
				return err
			}
		}
		return nil
	})
}

type sourceRow struct {
	id       int64
	sourceID string
}

func scanSource(scan func(...any) error) (row sourceRow, err error) {
	err = scan(&row.id, &row.sourceID)
	return row, err
}

// syncTodos stores the to-do list, then fetches the description and
// attachments of open assignments that lack them. Details are a bonus: ones
// that cannot be fetched are counted and retried on the next sync.
func (s *Service) syncTodos(session *Session) (count, missing int, err error) {
	if err := session.coursesLogin(); err != nil {
		return 0, 0, err
	}
	todos, err := session.fetchTodos()
	if err != nil {
		return 0, 0, err
	}
	if err := storeTodos(s.conn, todos); err != nil {
		return 0, 0, err
	}
	pending, err := db.All(s.conn, scanSource, `SELECT id, source_id FROM assignments
		WHERE source = 'courses' AND status = 'open' AND details_at IS NULL
		ORDER BY due_at IS NULL, due_at LIMIT ?`, detailsPerSync)
	if err != nil {
		return 0, 0, err
	}
	for _, row := range pending {
		description, attachments, err := session.fetchActivity(row.sourceID)
		if err != nil {
			missing++
			continue
		}
		if _, err := s.conn.Exec("UPDATE assignments SET description = ?, attachments = ?, details_at = ? WHERE id = ?",
			nonEmpty(description), jsonx.String(attachments), clock.ISO(time.Now()), row.id); err != nil {
			return 0, 0, err
		}
	}
	return len(todos), missing, nil
}
