package schedule

import (
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// A Tuesday.
const studyNow = "2026-11-10T09:00:00+08:00"

func studyDB(t *testing.T) *sql.DB {
	t.Helper()
	conn := newDB(t)
	mustExec(t, conn, `
		INSERT INTO assignments (id, course, title, due_at, status) VALUES
		  (1, '数据结构', '实验三', '2026-11-12T23:59:00+08:00', 'open'),
		  (2, '数据结构', '实验二', '2026-11-08T23:59:00+08:00', 'open'),
		  (3, '大学物理', '第七章习题', '2026-11-30T23:59:00+08:00', 'open'),
		  (4, '大学物理', '第六章习题', '2026-11-01T23:59:00+08:00', 'done'),
		  (5, NULL, '读论文', NULL, 'open');
		INSERT INTO study_blocks (id, assignment_id, title, starts_at, ends_at, estimated_minutes, done) VALUES
		  (1, 1, '写实验三（上）', '2026-11-09T19:00:00+08:00', '2026-11-09T21:00:00+08:00', 120, 1),
		  (2, 1, '写实验三（下）', '2026-11-11T19:00:00+08:00', '2026-11-11T20:30:00+08:00', 90, 0),
		  (3, 3, '物理习题', '2026-11-17T19:00:00+08:00', '2026-11-17T20:00:00+08:00', 60, 0),
		  (4, NULL, '背单词', '2026-11-15T22:00:00+08:00', '2026-11-15T22:30:00+08:00', 30, 0);`)
	return conn
}

func TestBlocksOverlappingARangeWithTheirAssignment(t *testing.T) {
	blocks, err := ListBlocks(studyDB(t), at(t, "2026-11-09T00:00:00+08:00"), at(t, "2026-11-16T00:00:00+08:00"))
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, block := range blocks {
		ids = append(ids, block.ID)
	}
	if want := []int64{1, 2, 4}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	first := blocks[0]
	if first.AssignmentID == nil || *first.AssignmentID != 1 || *first.AssignmentTitle != "实验三" || *first.Course != "数据结构" ||
		first.Title != "写实验三（上）" || first.Start != "2026-11-09T11:00:00.000Z" || first.End != "2026-11-09T13:00:00.000Z" ||
		first.Minutes != 120 || !first.Done {
		t.Errorf("first block = %+v", first)
	}
	if last := blocks[2]; last.AssignmentID != nil || last.AssignmentTitle != nil || last.Course != nil {
		t.Errorf("block without an assignment = %+v", last)
	}
}

func TestBlockChangesAreValidated(t *testing.T) {
	change, err := ParseBlockChange(map[string]any{"done": true})
	if err != nil || change.Done == nil || !*change.Done {
		t.Errorf("done = %+v, %v", change, err)
	}
	change, err = ParseBlockChange(map[string]any{"title": " 新标题 "})
	if err != nil || change.Title != "新标题" {
		t.Errorf("title = %+v, %v", change, err)
	}

	cases := map[string]struct {
		body    map[string]any
		message string
	}{
		"nothing to change": {map[string]any{}, "没有要修改的内容"},
		"done not a bool":   {map[string]any{"done": "yes"}, "done 必须是布尔值"},
		"blank title":       {map[string]any{"title": " "}, "标题不能为空"},
		"start without end": {map[string]any{"startsAt": "2026-11-11T19:00:00+08:00"}, "需要同时提供有效的开始和结束时间"},
		"end before start":  {map[string]any{"startsAt": "2026-11-11T20:00:00+08:00", "endsAt": "2026-11-11T19:00:00+08:00"}, "结束时间必须晚于开始时间"},
	}
	for name, c := range cases {
		_, err := ParseBlockChange(c.body)
		var bad *fault.Error
		if !errors.As(err, &bad) || bad.Message != c.message {
			t.Errorf("%s: %v, want %q", name, err, c.message)
		}
	}
}

func TestBlockChangeMinutesAreRounded(t *testing.T) {
	change, err := ParseBlockChange(map[string]any{
		"startsAt": "2026-11-12T10:00:00+08:00",
		"endsAt":   "2026-11-12T10:45:00+08:00",
	})
	if err != nil || change.Minutes != 45 {
		t.Errorf("change = %+v, %v", change, err)
	}
	if got := Minutes(at(t, "2026-11-12T10:00:00Z"), at(t, "2026-11-12T10:00:30Z")); got != 1 {
		t.Errorf("30 seconds rounds to %d minutes, want 1", got)
	}
}

func TestBlockUpdatesMarkDoneTitleAndTime(t *testing.T) {
	conn := studyDB(t)
	now := at(t, studyNow)

	if err := UpdateBlock(conn, 2, BlockChange{Done: boolPtr(true)}, now); err != nil {
		t.Fatal(err)
	}
	var done int
	var doneAt *string
	if err := conn.QueryRow("SELECT done, done_at FROM study_blocks WHERE id = 2").Scan(&done, &doneAt); err != nil {
		t.Fatal(err)
	}
	if done != 1 || doneAt == nil || *doneAt != "2026-11-10T01:00:00.000Z" {
		t.Errorf("done = %d, done_at = %v", done, doneAt)
	}

	if err := UpdateBlock(conn, 2, BlockChange{Done: boolPtr(false)}, now); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow("SELECT done, done_at FROM study_blocks WHERE id = 2").Scan(&done, &doneAt); err != nil {
		t.Fatal(err)
	}
	if done != 0 || doneAt != nil {
		t.Errorf("after undoing: done = %d, done_at = %v", done, doneAt)
	}

	if err := UpdateBlock(conn, 2, BlockChange{Title: "改名", Minutes: 45,
		StartsAt: "2026-11-12T10:00:00+08:00", EndsAt: "2026-11-12T10:45:00+08:00"}, now); err != nil {
		t.Fatal(err)
	}
	var title, starts string
	var minutes int
	if err := conn.QueryRow("SELECT title, starts_at, estimated_minutes FROM study_blocks WHERE id = 2").Scan(&title, &starts, &minutes); err != nil {
		t.Fatal(err)
	}
	if title != "改名" || starts != "2026-11-12T10:00:00+08:00" || minutes != 45 {
		t.Errorf("after the edit: %q, %q, %d", title, starts, minutes)
	}

	var missing *fault.Error
	if err := UpdateBlock(conn, 99, BlockChange{Title: "x"}, now); !errors.As(err, &missing) || missing.Status != 404 {
		t.Errorf("missing block: %v", err)
	}
}

func boolPtr(value bool) *bool { return &value }

func TestWeekStartsOnMondayInBeijingTime(t *testing.T) {
	cases := map[string]string{
		studyNow:                    "2026-11-08T16:00:00.000Z",
		"2026-11-15T23:59:00+08:00": "2026-11-08T16:00:00.000Z",
		"2026-11-16T00:00:00+08:00": "2026-11-15T16:00:00.000Z",
		"2026-11-08T00:00:00+08:00": "2026-11-01T16:00:00.000Z",
	}
	for now, want := range cases {
		if got := clock.ISO(WeekStart(at(t, now))); got != want {
			t.Errorf("WeekStart(%s) = %s, want %s", now, got, want)
		}
	}
}

func TestProgressSummarisesTheWeekCoursesAndDeadlines(t *testing.T) {
	progress, err := ReadProgress(studyDB(t), at(t, studyNow))
	if err != nil {
		t.Fatal(err)
	}
	wantWeek := Week{Start: "2026-11-08T16:00:00.000Z", Blocks: 3, BlocksDone: 1, Minutes: 240, MinutesDone: 120}
	if progress.Week != wantWeek {
		t.Errorf("week = %+v, want %+v", progress.Week, wantWeek)
	}

	// 未归类 and 大学物理 both have one open assignment; 大学物理 sorts first by pinyin.
	wantCourses := []CourseProgress{
		{Course: "数据结构", OpenAssignments: 2, Blocks: 2, BlocksDone: 1},
		{Course: "大学物理", OpenAssignments: 1, Blocks: 1, BlocksDone: 0},
		{Course: "未归类", OpenAssignments: 1, Blocks: 0, BlocksDone: 0},
	}
	if !reflect.DeepEqual(progress.Courses, wantCourses) {
		t.Errorf("courses = %+v, want %+v", progress.Courses, wantCourses)
	}

	if len(progress.Overdue) != 1 || progress.Overdue[0].Title != "实验二" {
		t.Errorf("overdue = %+v", progress.Overdue)
	}
	wantUpcoming := []ProgressAssignment{{
		ID: 1, Course: strPtr("数据结构"), Title: "实验三", DueAt: "2026-11-12T15:59:00.000Z", Blocks: 2, BlocksDone: 1,
	}}
	if !reflect.DeepEqual(progress.Upcoming, wantUpcoming) {
		t.Errorf("upcoming = %+v, want %+v", progress.Upcoming, wantUpcoming)
	}
}

func strPtr(text string) *string { return &text }

func TestAnEmptyDatabaseGivesZerosNotErrors(t *testing.T) {
	progress, err := ReadProgress(newDB(t), at(t, studyNow))
	if err != nil {
		t.Fatal(err)
	}
	if progress.Week.Blocks != 0 || progress.Week.BlocksDone != 0 || progress.Week.Minutes != 0 {
		t.Errorf("week = %+v", progress.Week)
	}
	if progress.Courses == nil || progress.Overdue == nil || progress.Upcoming == nil || len(progress.Courses) != 0 {
		t.Errorf("lists must be empty, not null: %+v", progress)
	}
}

// courseOrder reads the course names of the progress overview, in order, for
// a database holding one open assignment per name.
func courseOrder(t *testing.T, names []string) []string {
	t.Helper()
	conn := newDB(t)
	for i, name := range names {
		mustExec(t, conn, fmt.Sprintf("INSERT INTO assignments (id, course, title, status) VALUES (%d, '%s', 'x', 'open')", i+1, name))
	}
	progress, err := ReadProgress(conn, at(t, studyNow))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, course := range progress.Courses {
		got = append(got, course.Course)
	}
	return got
}

// Courses with equal open counts sort by pinyin, as the zh-CN locale did.
func TestCourseNamesSortByPinyin(t *testing.T) {
	got := courseOrder(t, []string{"艺术", "数据结构", "中国近代史", "大学物理", "形势与政策"})
	if want := []string{"大学物理", "数据结构", "形势与政策", "艺术", "中国近代史"}; !reflect.DeepEqual(got, want) {
		t.Errorf("courses = %v, want %v", got, want)
	}
}

func TestLatinCourseNamesSortAfterChineseOnes(t *testing.T) {
	got := courseOrder(t, []string{"Physics", "大学物理"})
	if want := []string{"大学物理", "Physics"}; !reflect.DeepEqual(got, want) {
		t.Errorf("courses = %v, want %v", got, want)
	}
	got = courseOrder(t, []string{"大学English", "C程序设计", "大学英语", "3D打印", "大学"})
	if want := []string{"3D打印", "大学", "大学英语", "大学English", "C程序设计"}; !reflect.DeepEqual(got, want) {
		t.Errorf("courses = %v, want %v", got, want)
	}
}

// Blocks written by the TypeScript version: offsets in one row, UTC in
// another, and an empty reminder list.
func TestBlocksWrittenByTheOldVersionAreRead(t *testing.T) {
	conn := newDB(t)
	mustExec(t, conn, `INSERT INTO study_blocks (id, title, starts_at, ends_at, estimated_minutes, done, reminders) VALUES
		(1, '复习', '2026-11-19T10:00:00Z', '2026-11-19T10:30:00Z', 30, 0, '[]'),
		(2, '背诵', '2026-11-19T19:00:00+08:00', '2026-11-19T19:45:00+08:00', 45, 1, NULL)`)
	blocks, err := ListBlocks(conn, at(t, "2026-11-19T00:00:00+08:00"), at(t, "2026-11-20T00:00:00+08:00"))
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 2 {
		t.Fatalf("blocks = %d", len(blocks))
	}
	if blocks[0].Start != "2026-11-19T10:00:00.000Z" || blocks[0].End != "2026-11-19T10:30:00.000Z" || blocks[0].Done {
		t.Errorf("UTC row = %+v", blocks[0])
	}
	if blocks[1].Start != "2026-11-19T11:00:00.000Z" || blocks[1].End != "2026-11-19T11:45:00.000Z" || !blocks[1].Done {
		t.Errorf("offset row = %+v", blocks[1])
	}
}

func TestBlocksAreSortedByStartTime(t *testing.T) {
	conn := newDB(t)
	mustExec(t, conn, `INSERT INTO study_blocks (id, title, starts_at, ends_at, estimated_minutes) VALUES
		(1, '晚', '2026-11-19T20:00:00+08:00', '2026-11-19T21:00:00+08:00', 60),
		(2, '早', '2026-11-19T08:00:00+08:00', '2026-11-19T09:00:00+08:00', 60)`)
	blocks, err := ListBlocks(conn, at(t, "2026-11-19T00:00:00+08:00"), at(t, "2026-11-20T00:00:00+08:00"))
	if err != nil {
		t.Fatal(err)
	}
	if blocks[0].Title != "早" || blocks[1].Title != "晚" {
		t.Errorf("order = %s, %s", blocks[0].Title, blocks[1].Title)
	}
}

func TestDeletingABlockReportsWhetherItExisted(t *testing.T) {
	conn := studyDB(t)
	if found, err := DeleteBlock(conn, 4); err != nil || !found {
		t.Errorf("delete = %v, %v", found, err)
	}
	if found, err := DeleteBlock(conn, 4); err != nil || found {
		t.Errorf("delete again = %v, %v", found, err)
	}
	if n, _ := db.Count(conn, "SELECT count(*) FROM study_blocks"); n != 3 {
		t.Errorf("blocks left = %d, want 3", n)
	}
}

func TestSettingDoneRecordsTheTime(t *testing.T) {
	conn := studyDB(t)
	if found, err := SetBlockDone(conn, 3, true, at(t, studyNow)); err != nil || !found {
		t.Fatalf("SetBlockDone = %v, %v", found, err)
	}
	var stamp *string
	if err := conn.QueryRow("SELECT done_at FROM study_blocks WHERE id = 3").Scan(&stamp); err != nil {
		t.Fatal(err)
	}
	if stamp == nil || *stamp != "2026-11-10T01:00:00.000Z" {
		t.Errorf("done_at = %v", stamp)
	}
}
