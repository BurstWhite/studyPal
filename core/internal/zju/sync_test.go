package zju

import (
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// syncNow is 2026-11-10 09:00 in Beijing: the 2026-2027 term is in progress.
var syncNow = time.Date(2026, 11, 10, 9, 0, 0, 0, clock.Beijing)

const (
	testUsername = "3200100001"
	testPassword = "correct horse"
)

func todoRecord(id int, title string) map[string]any {
	return map[string]any{
		"id": id, "title": title, "course_name": "数据结构", "course_id": 778,
		"type": "homework", "end_time": "2026-11-20T15:59:00Z", "is_student": true,
	}
}

// newSyncService returns a service whose account is already saved, so the
// fake counts only the sign-ins a sync makes.
func newSyncService(t *testing.T, zju *fakeZJU) (*Service, *sql.DB, fakeSecrets) {
	t.Helper()
	conn := openDatabase(t)
	secrets := fakeSecrets{}
	savedAccount(t, conn, secrets, testUsername, testPassword)
	service := New(conn, secrets, zju)
	service.now = func() time.Time { return syncNow }
	return service, conn, secrets
}

// rowsOf returns every row of a query as text; NULL reads as "<NULL>".
func rowsOf(t *testing.T, conn *sql.DB, query string, args ...any) [][]string {
	t.Helper()
	rows, err := conn.Query(query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var result [][]string
	for rows.Next() {
		values := make([]sql.NullString, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			t.Fatal(err)
		}
		row := make([]string, len(columns))
		for i, value := range values {
			row[i] = "<NULL>"
			if value.Valid {
				row[i] = value.String
			}
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

func mustExec(t *testing.T, conn *sql.DB, statement string) {
	t.Helper()
	if _, err := conn.Exec(statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

func countRows(t *testing.T, conn *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func mustSync(t *testing.T, service *Service, captcha string) Result {
	t.Helper()
	result, err := service.Sync(captcha)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func countOf(t *testing.T, part Part) int {
	t.Helper()
	if !part.OK || part.Count == nil {
		t.Fatalf("part not stored: %+v", part)
	}
	return *part.Count
}

func TestSyncStoresClassesExamsAndCourseworkEndToEnd(t *testing.T) {
	zju := newFakeZJU(t, testPassword, []any{todoRecord(1, "实验三"), todoRecord(2, "实验四")})
	service, conn, _ := newSyncService(t, zju)

	result := mustSync(t, service, "")
	if countOf(t, result.Timetable) != 15 || countOf(t, result.Exams) != 1 || countOf(t, result.Assignments) != 2 {
		t.Fatalf("result = %+v", result)
	}

	// The exam still listed as "考试周第3天" has no date and is not stored.
	if got := rowsOf(t, conn, "SELECT title, location, notes, starts_at, ends_at FROM events WHERE source = 'exam'"); !reflect.DeepEqual(got, [][]string{{
		"期末考试：数据结构", "西1-202", "座位号：23", "2027-01-12T08:00:00+08:00", "2027-01-12T10:00:00+08:00",
	}}) {
		t.Errorf("exam rows = %v", got)
	}

	classes := rowsOf(t, conn, "SELECT title, location, notes, starts_at, ends_at FROM events WHERE source = 'zdbk' ORDER BY starts_at")
	if len(classes) != 15 { // Mondays of both halves, minus the 10-05 holiday
		t.Fatalf("classes = %d, want 15", len(classes))
	}
	if want := []string{"数据结构", "紫金港东1-101", "教师：张三", "2026-09-14T08:00:00+08:00", "2026-09-14T09:35:00+08:00"}; !reflect.DeepEqual(classes[0], want) {
		t.Errorf("first class = %v, want %v", classes[0], want)
	}
	if last := classes[len(classes)-1][3]; last != "2026-12-28T08:00:00+08:00" {
		t.Errorf("last class starts %s", last)
	}

	got := rowsOf(t, conn, `SELECT title, status, due_at, kind, url, description, attachments
		FROM assignments WHERE source = 'courses' ORDER BY id`)
	want := [][]string{
		{"实验三", "open", "2026-11-20T15:59:00.000Z", "homework",
			"https://courses.zju.edu.cn/course/778/learning-activity#/1", "作业 1 的说明", `["附件1.pdf"]`},
		{"实验四", "open", "2026-11-20T15:59:00.000Z", "homework",
			"https://courses.zju.edu.cn/course/778/learning-activity#/2", "作业 2 的说明", `["附件2.pdf"]`},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("assignments = %v\nwant %v", got, want)
	}

	// A second sync replaces the classes instead of duplicating them, and
	// closes the item that is no longer listed.
	zju.todos = []any{todoRecord(2, "实验四")}
	mustSync(t, service, "")
	if n := countRows(t, conn, "SELECT count(*) FROM events"); n != 16 {
		t.Errorf("events after the second sync = %d, want 16", n)
	}
	// Details already fetched are not requested again.
	if !reflect.DeepEqual(zju.activityCalls, []string{"1", "2"}) {
		t.Errorf("activity requests = %v", zju.activityCalls)
	}
	if got := rowsOf(t, conn, "SELECT title, status FROM assignments WHERE source = 'courses' ORDER BY id"); !reflect.DeepEqual(got, [][]string{
		{"实验三", "done"}, {"实验四", "open"},
	}) {
		t.Errorf("statuses after the second sync = %v", got)
	}

	if got := rowsOf(t, conn, "SELECT source, ok, item_count FROM sync_log ORDER BY id"); len(got) != 6 ||
		!reflect.DeepEqual(got[:3], [][]string{{"zdbk", "1", "15"}, {"exam", "1", "1"}, {"courses", "1", "2"}}) {
		t.Errorf("sync log = %v", got)
	}
}

func TestRemindersSetOnClassesAndExamsSurviveTheNextSync(t *testing.T) {
	zju := newFakeZJU(t, testPassword, []any{})
	service, conn, _ := newSyncService(t, zju)
	mustSync(t, service, "")
	mustExec(t, conn, "UPDATE events SET reminders = '[15]' WHERE source = 'zdbk' AND starts_at LIKE '2026-11-09%'")
	mustExec(t, conn, "UPDATE events SET reminders = '[120]' WHERE source = 'exam'")

	mustSync(t, service, "")
	if got := rowsOf(t, conn, `SELECT source, substr(starts_at, 1, 10), reminders FROM events
		WHERE reminders IS NOT NULL ORDER BY source`); !reflect.DeepEqual(got, [][]string{
		{"exam", "2027-01-12", "[120]"}, {"zdbk", "2026-11-09", "[15]"},
	}) {
		t.Errorf("reminders = %v", got)
	}
	if n := countRows(t, conn, "SELECT count(*) FROM events"); n != 16 {
		t.Errorf("events = %d, want 16", n)
	}
}

func TestDetailsThatCannotBeFetchedDoNotFailTheSyncAndAreRetried(t *testing.T) {
	zju := newFakeZJU(t, testPassword, []any{todoRecord(1, "实验三"), todoRecord(2, "实验四")})
	zju.brokenActivities["2"] = true
	service, conn, _ := newSyncService(t, zju)

	first := mustSync(t, service, "")
	if !first.Assignments.OK || countOf(t, first.Assignments) != 2 || first.Assignments.Message != "有 1 项的作业详情没有取到" {
		t.Errorf("assignments = %+v", first.Assignments)
	}
	if got := rowsOf(t, conn, "SELECT description FROM assignments WHERE source = 'courses' ORDER BY id"); !reflect.DeepEqual(got,
		[][]string{{"作业 1 的说明"}, {"<NULL>"}}) {
		t.Errorf("descriptions = %v", got)
	}

	mustSync(t, service, "")
	// Only the one that failed is asked for again.
	calls := slices.Clone(zju.activityCalls)
	slices.Sort(calls)
	if !reflect.DeepEqual(calls, []string{"1", "2", "2"}) {
		t.Errorf("activity requests = %v", zju.activityCalls)
	}
}

func TestAWrongPasswordFailsEveryPartAndStoresNothing(t *testing.T) {
	zju := newFakeZJU(t, "something else", []any{todoRecord(1, "实验三")})
	service, conn, _ := newSyncService(t, zju)
	mustExec(t, conn, `INSERT INTO events (source, source_id, title, starts_at, ends_at)
		VALUES ('zdbk', 'old', '旧课', '2026-09-14T08:00:00+08:00', '2026-09-14T09:00:00+08:00')`)

	result := mustSync(t, service, "")
	for name, part := range map[string]Part{"timetable": result.Timetable, "exams": result.Exams, "assignments": result.Assignments} {
		if part.OK || part.Message != "用户名或密码错误" {
			t.Errorf("%s = %+v", name, part)
		}
	}
	if zju.timetableCalls != 0 {
		t.Errorf("timetable requests = %d, want 0", zju.timetableCalls)
	}
	// Classes from the last good sync are kept.
	if n := countRows(t, conn, "SELECT count(*) FROM events"); n != 1 {
		t.Errorf("events = %d, want 1", n)
	}
	if n := countRows(t, conn, "SELECT count(*) FROM assignments"); n != 0 {
		t.Errorf("assignments = %d, want 0", n)
	}
}

func TestOneSourceFailingDoesNotStopTheOthers(t *testing.T) {
	zju := newFakeZJU(t, testPassword, []any{todoRecord(1, "实验三")})
	zju.examsDown = true
	service, _, _ := newSyncService(t, zju)

	result := mustSync(t, service, "")
	if result.Exams.OK || result.Exams.Message != "教务网考试接口返回 HTTP 500" {
		t.Errorf("exams = %+v", result.Exams)
	}
	if countOf(t, result.Timetable) != 15 || countOf(t, result.Assignments) != 1 {
		t.Errorf("result = %+v", result)
	}
}

func TestACoursesFailureLeavesTheTimetableStored(t *testing.T) {
	zju := newFakeZJU(t, testPassword, []any{})
	zju.todosDown = true
	service, conn, _ := newSyncService(t, zju)

	result := mustSync(t, service, "")
	if result.Assignments.OK || result.Assignments.Message != "学在浙大作业接口返回 HTTP 500" {
		t.Errorf("assignments = %+v", result.Assignments)
	}
	if countOf(t, result.Timetable) != 15 {
		t.Errorf("timetable = %+v", result.Timetable)
	}
	if n := countRows(t, conn, "SELECT count(*) FROM events WHERE source = 'zdbk'"); n != 15 {
		t.Errorf("classes = %d, want 15", n)
	}
}

func TestACaptchaPausesTheTimetableAndTheAnswerResumesTheSameSession(t *testing.T) {
	zju := newFakeZJU(t, testPassword, []any{todoRecord(1, "实验三")})
	zju.captcha = "x7k2"
	service, conn, _ := newSyncService(t, zju)

	first := mustSync(t, service, "")
	if first.Timetable.OK {
		t.Error("the timetable succeeded without the captcha")
	}
	if first.Captcha == nil || first.Captcha.ImageDataURL != "data:image/jpeg;base64,AQID" {
		t.Fatalf("captcha = %+v", first.Captcha)
	}
	// Coursework and exams do not depend on the captcha.
	if countOf(t, first.Assignments) != 1 || countOf(t, first.Exams) != 1 {
		t.Errorf("result = %+v", first)
	}
	if n := countRows(t, conn, "SELECT count(*) FROM events WHERE source = 'zdbk'"); n != 0 {
		t.Errorf("classes before the answer = %d", n)
	}

	second := mustSync(t, service, "x7k2")
	if countOf(t, second.Timetable) != 15 || second.Captcha != nil {
		t.Errorf("after the answer: %+v", second)
	}
	if zju.loginAttempts != 1 {
		t.Errorf("sign-ins = %d, want 1", zju.loginAttempts)
	}
}

func TestSaveAccountRejectsAWrongPasswordAndKeepsNothing(t *testing.T) {
	zju := newFakeZJU(t, testPassword, []any{})
	conn := openDatabase(t)
	secrets := fakeSecrets{}
	service := New(conn, secrets, zju)

	err := service.SaveAccount(testUsername, "wrong")
	var failure *fault.Error
	if !errors.As(err, &failure) || failure.Status != 400 || failure.Message != "用户名或密码错误" {
		t.Fatalf("error = %v", err)
	}
	if _, stored := secrets[passwordSecret]; stored {
		t.Error("the password was stored")
	}
	if account, _ := service.Account(); account.Username != nil {
		t.Errorf("username = %v", *account.Username)
	}
}

func TestSaveAccountStoresTheUsernameAndKeepsThePasswordInTheKeychain(t *testing.T) {
	zju := newFakeZJU(t, testPassword, []any{})
	conn := openDatabase(t)
	secrets := fakeSecrets{}
	service := New(conn, secrets, zju)

	if err := service.SaveAccount(testUsername, testPassword); err != nil {
		t.Fatal(err)
	}
	if secrets[passwordSecret] != testPassword {
		t.Errorf("keychain = %q", secrets[passwordSecret])
	}
	account, err := service.Account()
	if err != nil || account.Username == nil || *account.Username != testUsername {
		t.Errorf("account = %+v, %v", account, err)
	}
	if n := countRows(t, conn, "SELECT count(*) FROM settings WHERE value LIKE '%3200100001%'"); n != 1 {
		t.Errorf("settings rows holding the username = %d", n)
	}
	if zju.loginAttempts != 1 {
		t.Errorf("sign-ins = %d, want 1", zju.loginAttempts)
	}
}

func TestSaveAccountNeedsBothFields(t *testing.T) {
	service := New(openDatabase(t), fakeSecrets{}, newFakeZJU(t, testPassword, []any{}))
	var failure *fault.Error
	if err := service.SaveAccount("", "x"); !errors.As(err, &failure) || failure.Status != 400 || failure.Message != "请填写学号和密码" {
		t.Errorf("error = %v", err)
	}
}

func TestSyncWithoutAnAccountAsksForOne(t *testing.T) {
	service := New(openDatabase(t), fakeSecrets{}, newFakeZJU(t, testPassword, []any{}))
	var failure *fault.Error
	if _, err := service.Sync(""); !errors.As(err, &failure) || failure.Message != "还没有保存浙大账号" {
		t.Errorf("error = %v", err)
	}
}

func TestRemovingTheAccountKeepsSyncedData(t *testing.T) {
	zju := newFakeZJU(t, testPassword, []any{todoRecord(1, "实验三")})
	service, conn, secrets := newSyncService(t, zju)
	mustSync(t, service, "")

	if err := service.RemoveAccount(); err != nil {
		t.Fatal(err)
	}
	if _, stored := secrets[passwordSecret]; stored {
		t.Error("the password is still in the keychain")
	}
	if account, _ := service.Account(); account.Username != nil {
		t.Errorf("username = %v", *account.Username)
	}
	if n := countRows(t, conn, "SELECT count(*) FROM events"); n != 16 {
		t.Errorf("events = %d, want 16", n)
	}
	account, _ := service.Account()
	if account.LastSync.Timetable == nil || !account.LastSync.Timetable.OK ||
		account.LastSync.Timetable.ItemCount == nil || *account.LastSync.Timetable.ItemCount != 15 {
		t.Errorf("last sync = %+v", account.LastSync.Timetable)
	}
}

func TestStoringTodosKeepsStatusRearmsOnANewDeadlineAndClosesVanishedItems(t *testing.T) {
	conn := openDatabase(t)
	item := func(id string, dueAt *string) todo {
		course, kind := "课", "homework"
		return todo{id: id, title: "作业" + id, course: &course, dueAt: dueAt, kind: &kind}
	}
	due := func(text string) *string { return &text }

	if err := storeTodos(conn, []todo{
		item("1", due("2026-11-20T15:59:00.000Z")),
		item("2", nil),
		item("3", nil),
	}); err != nil {
		t.Fatal(err)
	}
	mustExec(t, conn, "UPDATE assignments SET notified_48h = 1 WHERE source_id IN ('1', '2')")
	mustExec(t, conn, "UPDATE assignments SET status = 'dismissed' WHERE source_id = '2'")

	if err := storeTodos(conn, []todo{
		item("1", due("2026-11-25T15:59:00.000Z")),
		item("2", nil),
	}); err != nil {
		t.Fatal(err)
	}
	got := rowsOf(t, conn, "SELECT source_id, status, due_at, notified_48h FROM assignments ORDER BY source_id")
	want := [][]string{
		// A new deadline re-arms the reminders.
		{"1", "open", "2026-11-25T15:59:00.000Z", "0"},
		// The user's dismissal and unchanged reminders are kept.
		{"2", "dismissed", "<NULL>", "1"},
		// Gone from the list: submitted or closed, so done.
		{"3", "done", "<NULL>", "0"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("assignments = %v\nwant %v", got, want)
	}
}
