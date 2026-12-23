package syscal

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/host"
)

// fakeCalendar stands in for the EventKit helper: one calendar holding events
// by id. Its behaviour follows the old TypeScript fake, so the tests read the
// same way.
type fakeCalendar struct {
	// mu guards every field: a scheduled push may run on another goroutine.
	mu         sync.Mutex
	calendarID *string // nil once the calendar is deleted
	events     map[string]string
	requests   []host.CalendarRequest
	calendars  int
	nextEvent  int
	// failure, when set, is the answer to every request.
	failure *host.CalendarResponse
	// dropIDs lists item keys the helper "forgets" to confirm.
	dropIDs []string
}

func newFakeCalendar() *fakeCalendar {
	id := "CAL-1"
	return &fakeCalendar{calendarID: &id, events: map[string]string{}, calendars: 1}
}

func (f *fakeCalendar) run(_ context.Context, request host.CalendarRequest) (host.CalendarResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, request)
	if f.failure != nil {
		return *f.failure, nil
	}
	response := host.CalendarResponse{OK: true, EventIDs: map[string]string{}}
	if request.Clear {
		if request.CalendarID != nil && f.calendarID != nil && *request.CalendarID == *f.calendarID {
			f.calendarID = nil
			f.events = map[string]string{}
		}
		return response, nil
	}
	if f.calendarID == nil || (request.CalendarID != nil && *request.CalendarID != *f.calendarID) {
		// The calendar the caller knew is gone: make a new, empty one.
		f.calendars++
		id := fmt.Sprintf("CAL-%d", f.calendars)
		f.calendarID = &id
		f.events = map[string]string{}
		response.CalendarRecreated = request.CalendarID != nil
		if response.CalendarRecreated {
			response.CalendarID = id
			return response, nil
		}
	}
	response.CalendarID = *f.calendarID
	for _, id := range request.Verify {
		if _, ok := f.events[id]; !ok {
			response.Missing = append(response.Missing, id)
		}
	}
	for _, id := range request.Deletes {
		delete(f.events, id)
	}
	for _, item := range request.Upserts {
		id := ""
		if item.EventID != nil {
			if _, ok := f.events[*item.EventID]; ok {
				id = *item.EventID
			}
		}
		if id == "" {
			f.nextEvent++
			id = fmt.Sprintf("EV-%d", f.nextEvent)
		}
		f.events[id] = item.Title
		response.EventIDs[item.Key] = id
	}
	for _, key := range f.dropIDs {
		delete(response.EventIDs, key)
	}
	return response, nil
}

// service builds a Service over a fresh database and the fake calendar.
func service(t *testing.T, rows string) (*Service, *sql.DB, *fakeCalendar) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := conn.Exec(rows); err != nil {
		t.Fatal(err)
	}
	fake := newFakeCalendar()
	return New(conn, fake.run), conn, fake
}

// calendarSeed is the calendar the old tests were written against.
const calendarSeed = `
	INSERT INTO events (id, source, title, starts_at, ends_at, rrule) VALUES
	  (1, 'manual', '组会', '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00', 'FREQ=WEEKLY;INTERVAL=2;UNTIL=20261231T155959Z');
	INSERT INTO events (id, source, title, starts_at, ends_at, all_day) VALUES
	  (2, 'manual', '运动会', '2026-11-12T00:00:00+08:00', '2026-11-14T00:00:00+08:00', 1);
	INSERT INTO assignments (id, course, title, due_at, status) VALUES
	  (1, '数据结构', '实验三', '2026-11-20T23:59:00+08:00', 'open'),
	  (2, '数据结构', '实验二', '2026-11-05T23:59:00+08:00', 'done'),
	  (3, '数据结构', '没有截止时间', NULL, 'open');
	INSERT INTO study_blocks (id, assignment_id, title, starts_at, ends_at, estimated_minutes, done) VALUES
	  (1, 1, '写实验三', '2026-11-18T19:00:00+08:00', '2026-11-18T21:00:00+08:00', 120, 0),
	  (2, 1, '已完成的块', '2026-11-17T19:00:00+08:00', '2026-11-17T21:00:00+08:00', 120, 1);`

func keysOf(items []host.CalendarItem) []string {
	keys := []string{}
	for _, item := range items {
		keys = append(keys, item.Key)
	}
	return keys
}

func itemNamed(t *testing.T, items []host.CalendarItem, key string) host.CalendarItem {
	t.Helper()
	for _, item := range items {
		if item.Key == key {
			return item
		}
	}
	t.Fatalf("no item %s in %v", key, keysOf(items))
	return host.CalendarItem{}
}

func items(t *testing.T, conn *sql.DB) []host.CalendarItem {
	t.Helper()
	list, err := BuildItems(conn)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestBuildItemsHoldsEventsOpenDeadlinesAndUnfinishedBlocks(t *testing.T) {
	_, conn, _ := service(t, calendarSeed)
	list := items(t, conn)
	if want := []string{"event-1", "event-2", "assignment-1", "block-1"}; !reflect.DeepEqual(keysOf(list), want) {
		t.Fatalf("keys = %v, want %v", keysOf(list), want)
	}

	weekly := list[0]
	if weekly.Start != "2026-11-10T06:00:00Z" || weekly.End != "2026-11-10T07:00:00Z" || weekly.AllDay {
		t.Errorf("weekly event = %+v", weekly)
	}
	if weekly.Alarms == nil || len(weekly.Alarms) != 0 {
		t.Errorf("alarms = %#v, want an empty non-nil list", weekly.Alarms)
	}
	if weekly.Rule == nil || weekly.Rule.Freq != "WEEKLY" || weekly.Rule.Interval != 2 || weekly.Rule.Until != "2026-12-31T15:59:59Z" || weekly.Rule.Count != 0 {
		t.Errorf("rule = %+v", weekly.Rule)
	}

	// All-day events keep the local dates they were entered with.
	allDay := list[1]
	if allDay.Start != "2026-11-12" || allDay.End != "2026-11-14" || !allDay.AllDay || allDay.Rule != nil {
		t.Errorf("all-day event = %+v", allDay)
	}

	// The deadline entry ends at the due time and starts 30 minutes before it;
	// alarms fire 48 h and 24 h before the due time.
	deadline := list[2]
	if deadline.Title != "截止：实验三" || deadline.Start != "2026-11-20T15:29:00Z" || deadline.End != "2026-11-20T15:59:00Z" ||
		deadline.Notes == nil || *deadline.Notes != "数据结构" || !reflect.DeepEqual(deadline.Alarms, []int{2850, 1410}) {
		t.Errorf("deadline = %+v", deadline)
	}
}

func TestSyncedEventsAreKeyedBySourceNotRowID(t *testing.T) {
	_, conn, _ := service(t, `INSERT INTO events (id, source, source_id, title, starts_at, ends_at)
		VALUES (42, 'zdbk', '2026-2027-1|数据结构|2026-11-09|6', '数据结构',
		        '2026-11-09T13:25:00+08:00', '2026-11-09T15:50:00+08:00')`)
	list := items(t, conn)
	if list[0].Key != "zdbk:2026-2027-1|数据结构|2026-11-09|6" {
		t.Errorf("key = %s", list[0].Key)
	}
}

func TestRemindersBecomeAlarmsOnTopOfTheBuiltInOnes(t *testing.T) {
	_, conn, _ := service(t, `
		INSERT INTO events (id, source, source_id, title, starts_at, ends_at, reminders) VALUES
		  (1, 'manual', NULL, '组会', '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00', '[30]'),
		  (2, 'manual', NULL, '跑步', '2026-11-10T07:00:00+08:00', '2026-11-10T08:00:00+08:00', NULL),
		  (3, 'exam', 'x|final', '期末考试：数据结构', '2027-01-12T08:00:00+08:00', '2027-01-12T10:00:00+08:00', '[120]'),
		  (4, 'exam', 'y|final', '期末考试：大学物理', '2027-01-13T08:00:00+08:00', '2027-01-13T10:00:00+08:00', NULL);
		INSERT INTO assignments (id, title, due_at, status, reminders) VALUES
		  (1, '实验三', '2026-11-20T23:59:00+08:00', 'open', '[120, 10]'),
		  (2, '实验四', '2026-11-21T23:59:00+08:00', 'open', NULL);
		INSERT INTO study_blocks (id, title, starts_at, ends_at, estimated_minutes, reminders) VALUES
		  (1, '写实验三', '2026-11-18T19:00:00+08:00', '2026-11-18T21:00:00+08:00', 120, '[15]');`)
	got := map[string][]int{}
	for _, item := range items(t, conn) {
		got[item.Title] = item.Alarms
	}
	want := map[string][]int{
		"组会":        {30},
		"跑步":        {},
		"期末考试：数据结构": {10080, 1440, 120},
		"期末考试：大学物理": {10080, 1440},
		// Deadline alarms count from the entry's start, 30 minutes before the due time.
		"截止：实验三": {2850, 1410, 90, -20},
		"截止：实验四": {2850, 1410},
		"写实验三":   {15},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("alarms = %v, want %v", got, want)
	}
}

func TestFirstPushWritesEverythingThenNothing(t *testing.T) {
	s, _, fake := service(t, calendarSeed)
	ctx := context.Background()

	result, err := s.push(ctx, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || *result.Total != 4 || *result.Written != 4 || *result.Removed != 0 {
		t.Errorf("first push = %+v", result)
	}
	if len(fake.events) != 4 || fake.requests[0].CalendarID != nil {
		t.Errorf("calendar after the first push: %d events, request %+v", len(fake.events), fake.requests[0])
	}

	result, _ = s.push(ctx, false, false)
	if !result.OK || *result.Total != 4 || *result.Written != 0 || *result.Removed != 0 {
		t.Errorf("second push = %+v", result)
	}
	if len(fake.requests) != 1 {
		t.Errorf("the second push called the helper %d times", len(fake.requests))
	}
}

func TestLaterPushesSendOnlyChangesAndRemoveWhatIsGone(t *testing.T) {
	s, conn, fake := service(t, calendarSeed)
	ctx := context.Background()
	if _, err := s.push(ctx, false, false); err != nil {
		t.Fatal(err)
	}

	mustExec(t, conn, "UPDATE assignments SET due_at = '2026-11-21T23:59:00+08:00' WHERE id = 1")
	mustExec(t, conn, "UPDATE study_blocks SET done = 1 WHERE id = 1")
	mustExec(t, conn, "DELETE FROM events WHERE id = 2")

	result, err := s.push(ctx, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || *result.Total != 2 || *result.Written != 1 || *result.Removed != 2 {
		t.Errorf("result = %+v", result)
	}
	request := fake.requests[1]
	if request.CalendarID == nil || *request.CalendarID != "CAL-1" {
		t.Fatalf("calendar id = %v", request.CalendarID)
	}
	// The changed deadline reuses its existing system event, EV-3.
	if len(request.Upserts) != 1 || request.Upserts[0].Key != "assignment-1" || *request.Upserts[0].EventID != "EV-3" {
		t.Errorf("upserts = %+v", request.Upserts)
	}
	deletes := slices.Clone(request.Deletes)
	slices.Sort(deletes)
	if !reflect.DeepEqual(deletes, []string{"EV-2", "EV-4"}) || len(fake.events) != 2 {
		t.Errorf("deletes = %v, events left = %d", deletes, len(fake.events))
	}
}

func TestReminderChangeRewritesOnlyThatItem(t *testing.T) {
	s, conn, fake := service(t, `
		INSERT INTO events (id, title, starts_at, ends_at) VALUES
		  (1, '组会', '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00'),
		  (2, '跑步', '2026-11-10T07:00:00+08:00', '2026-11-10T08:00:00+08:00');`)
	ctx := context.Background()
	if _, err := s.push(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	mustExec(t, conn, "UPDATE events SET reminders = '[60]' WHERE id = 2")
	if _, err := s.push(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	upserts := fake.requests[1].Upserts
	if len(upserts) != 1 || upserts[0].Title != "跑步" || !reflect.DeepEqual(upserts[0].Alarms, []int{60}) {
		t.Errorf("upserts = %+v", upserts)
	}
}

func TestCalendarDeletedOutsideStudyPalIsRebuiltInFull(t *testing.T) {
	s, conn, fake := service(t, calendarSeed)
	ctx := context.Background()
	if _, err := s.push(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	// The user deletes the calendar in the Calendar app.
	fake.calendarID, fake.events = nil, map[string]string{}
	mustExec(t, conn, "UPDATE events SET title = '周会' WHERE id = 1")

	result, err := s.push(ctx, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || *result.Total != 4 || *result.Written != 4 || *result.Removed != 0 {
		t.Errorf("result = %+v", result)
	}
	if len(fake.events) != 4 {
		t.Errorf("events = %d, want 4", len(fake.events))
	}
	var id string
	if err := conn.QueryRow("SELECT value FROM settings WHERE key = 'system_calendar_id'").Scan(&id); err != nil || id != `"CAL-2"` {
		t.Errorf("stored calendar id = %s, %v", id, err)
	}
}

func TestDeniedAccessIsReportedAndNothingIsRecorded(t *testing.T) {
	s, conn, fake := service(t, calendarSeed)
	fake.failure = &host.CalendarResponse{Code: "denied", Error: "没有日历访问权限"}
	ctx := context.Background()

	result, err := s.push(ctx, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.OK || !strings.Contains(result.Message, "隐私与安全性") {
		t.Errorf("result = %+v", result)
	}
	if n, _ := db.Count(conn, "SELECT count(*) FROM calendar_links"); n != 0 {
		t.Errorf("links recorded = %d", n)
	}

	fake.failure = nil
	if result, _ = s.push(ctx, false, false); *result.Written != 4 {
		t.Errorf("after access is granted: %+v", result)
	}
}

func TestAnItemTheHelperDidNotConfirmIsRetried(t *testing.T) {
	s, _, fake := service(t, calendarSeed)
	ctx := context.Background()
	fake.dropIDs = []string{"block-1"}

	first, _ := s.push(ctx, false, false)
	if first.OK || first.Message != "有 1 项没有写入系统日历" {
		t.Errorf("first = %+v", first)
	}
	fake.dropIDs = nil
	second, _ := s.push(ctx, false, false)
	if !second.OK || *second.Total != 4 || *second.Written != 1 || *second.Removed != 0 {
		t.Errorf("second = %+v", second)
	}
}

func TestOrdinaryPushDoesNotNoticeEventsDeletedInTheCalendarApp(t *testing.T) {
	s, _, fake := service(t, calendarSeed)
	ctx := context.Background()
	if _, err := s.push(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	delete(fake.events, "EV-2")

	result, _ := s.push(ctx, false, false)
	if *result.Written != 0 || len(fake.events) != 3 {
		t.Errorf("result = %+v, events = %d", result, len(fake.events))
	}
}

func TestVerifyingPushWritesBackEventsDeletedInTheCalendarApp(t *testing.T) {
	const rows = `INSERT INTO events (title, starts_at, ends_at) VALUES
		('组会', '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00'),
		('跑步', '2026-11-10T07:00:00+08:00', '2026-11-10T08:00:00+08:00'),
		('答疑', '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00')`
	s, _, fake := service(t, rows)
	ctx := context.Background()
	if _, err := s.push(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	delete(fake.events, "EV-1")
	delete(fake.events, "EV-3")

	result, err := s.push(ctx, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || *result.Total != 3 || *result.Written != 2 || *result.Removed != 0 {
		t.Errorf("verifying push = %+v", result)
	}
	var titles []string
	for _, title := range fake.events {
		titles = append(titles, title)
	}
	slices.Sort(titles)
	if want := []string{"答疑", "组会", "跑步"}; !reflect.DeepEqual(titles, want) {
		t.Errorf("titles = %v, want %v", titles, want)
	}

	if result, _ = s.push(ctx, true, false); *result.Written != 0 {
		t.Errorf("with everything in place, verifying wrote %d", *result.Written)
	}
}

func TestVerifyingPushRebuildsADeletedCalendar(t *testing.T) {
	s, _, fake := service(t, calendarSeed)
	ctx := context.Background()
	if _, err := s.push(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	fake.calendarID, fake.events = nil, map[string]string{}

	result, err := s.push(ctx, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || *result.Total != 4 || *result.Written != 4 || *result.Removed != 0 {
		t.Errorf("result = %+v", result)
	}
	if len(fake.events) != 4 {
		t.Errorf("events = %d", len(fake.events))
	}
	status, _ := s.Status()
	if !status.HasCalendar {
		t.Error("no calendar on record after the rebuild")
	}
}

func TestDeniedAccessWhileVerifyingIsReported(t *testing.T) {
	s, _, fake := service(t, calendarSeed)
	ctx := context.Background()
	if _, err := s.push(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	fake.failure = &host.CalendarResponse{Code: "denied"}
	result, _ := s.push(ctx, true, false)
	if result.OK || !strings.Contains(result.Message, "隐私与安全性") {
		t.Errorf("result = %+v", result)
	}
}

func TestResyncingTheSameClassesWritesNothing(t *testing.T) {
	const rows = `INSERT INTO events (id, source, source_id, title, starts_at, ends_at)
		VALUES (1, 'zdbk', '2026-2027-1|数据结构|2026-11-09|6', '数据结构',
		        '2026-11-09T13:25:00+08:00', '2026-11-09T15:50:00+08:00')`
	s, conn, fake := service(t, rows)
	ctx := context.Background()
	if _, err := s.push(ctx, false, false); err != nil {
		t.Fatal(err)
	}

	// A sync deletes and re-inserts every class, which gives rows new ids.
	mustExec(t, conn, "DELETE FROM events")
	mustExec(t, conn, `INSERT INTO events (id, source, source_id, title, starts_at, ends_at)
		VALUES (42, 'zdbk', '2026-2027-1|数据结构|2026-11-09|6', '数据结构',
		        '2026-11-09T13:25:00+08:00', '2026-11-09T15:50:00+08:00')`)
	result, _ := s.push(ctx, false, false)
	if *result.Written != 0 || *result.Removed != 0 || len(fake.requests) != 1 {
		t.Errorf("result = %+v, helper calls = %d", result, len(fake.requests))
	}
}

func TestClearingDeletesTheCalendarAndSwitchesMirroringOff(t *testing.T) {
	s, conn, fake := service(t, calendarSeed)
	ctx := context.Background()
	if err := s.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.push(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	if status, _ := s.Status(); !status.Enabled || !status.HasCalendar {
		t.Fatalf("status before clearing = %+v", status)
	}

	result, err := s.Clear(ctx)
	if err != nil || !result.OK {
		t.Fatalf("Clear = %+v, %v", result, err)
	}
	if fake.calendarID != nil || len(fake.events) != 0 {
		t.Errorf("calendar after clearing: %v, %d events", fake.calendarID, len(fake.events))
	}
	last := fake.requests[len(fake.requests)-1]
	if !last.Clear || last.CalendarID == nil || *last.CalendarID != "CAL-1" {
		t.Errorf("clear request = %+v", last)
	}
	if n, _ := db.Count(conn, "SELECT count(*) FROM calendar_links"); n != 0 {
		t.Errorf("links after clearing = %d", n)
	}
	status, _ := s.Status()
	if status.Enabled || status.HasCalendar || status.Last != nil {
		t.Errorf("status after clearing = %+v", status)
	}
	if n, _ := db.Count(conn, "SELECT count(*) FROM events"); n != 2 {
		t.Errorf("studyPal's own events = %d, want 2", n)
	}

	// Switching it back on writes everything into a fresh calendar.
	if err := s.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	if result, _ = s.push(ctx, false, false); *result.Written != 4 {
		t.Errorf("push after re-enabling = %+v", result)
	}
	if fake.calendarID == nil || *fake.calendarID != "CAL-2" {
		t.Errorf("calendar after re-enabling = %v", fake.calendarID)
	}
}

func TestClearingWithNoCalendarDoesNotCallTheHelper(t *testing.T) {
	s, _, fake := service(t, calendarSeed)
	if result, err := s.Clear(context.Background()); err != nil || !result.OK {
		t.Errorf("Clear = %+v, %v", result, err)
	}
	if len(fake.requests) != 0 {
		t.Errorf("helper calls = %d", len(fake.requests))
	}
}

func TestAFailedClearKeepsTheRecordSoItCanBeTriedAgain(t *testing.T) {
	s, conn, fake := service(t, calendarSeed)
	ctx := context.Background()
	if _, err := s.push(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	fake.failure = &host.CalendarResponse{Code: "failed", Error: "磁盘错误"}

	result, err := s.Clear(ctx)
	if err != nil || result.OK || result.Message != "磁盘错误" {
		t.Errorf("Clear = %+v, %v", result, err)
	}
	if n, _ := db.Count(conn, "SELECT count(*) FROM calendar_links"); n != 4 {
		t.Errorf("links = %d, want 4", n)
	}
	if status, _ := s.Status(); !status.HasCalendar {
		t.Error("the calendar on record was forgotten")
	}
}

func TestPublicPushRecordsItsOutcome(t *testing.T) {
	s, _, _ := service(t, calendarSeed)
	if err := s.Push(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	status, err := s.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.Last == nil || !status.Last.OK || status.Last.Total == nil || *status.Last.Total != 4 {
		t.Errorf("last = %+v", status.Last)
	}
	if _, err := clock.Parse(status.Last.At); err != nil {
		t.Errorf("at = %q: %v", status.Last.At, err)
	}
}

func TestChangesWhileMirroringIsOnShareOneDelayedPush(t *testing.T) {
	s, _, fake := service(t, calendarSeed)
	s.Changed()
	if s.timer != nil {
		t.Fatal("a change was scheduled while mirroring is off")
	}
	if err := s.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		s.Changed()
	}
	time.Sleep(2500 * time.Millisecond)
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.requests) != 1 {
		t.Errorf("helper calls = %d, want one shared push", len(fake.requests))
	}
}

func mustExec(t *testing.T, conn *sql.DB, statement string) {
	t.Helper()
	if _, err := conn.Exec(statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}
