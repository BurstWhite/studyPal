package schedule

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
)

func assignmentTitles(list []Assignment) []string {
	titles := []string{}
	for _, assignment := range list {
		titles = append(titles, assignment.Title)
	}
	return titles
}

func TestOpenAssignmentsComeFirstSoonestDeadlineFirst(t *testing.T) {
	conn := newDB(t)
	mustExec(t, conn, `INSERT INTO assignments (id, title, due_at, status) VALUES
		(1, '晚交', '2026-11-20T23:59:00+08:00', 'open'),
		(2, '早交', '2026-11-12T23:59:00+08:00', 'open'),
		(3, '没有截止', NULL, 'open'),
		(4, '已做完', '2026-11-01T23:59:00+08:00', 'done'),
		(5, '已忽略', '2026-11-05T23:59:00+08:00', 'dismissed')`)
	list, err := ListAssignments(conn)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"早交", "晚交", "没有截止", "已做完", "已忽略"}
	if got := assignmentTitles(list); !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	if list[0].Attachments == nil || len(list[0].Attachments) != 0 {
		t.Errorf("attachments = %#v, want an empty non-nil slice", list[0].Attachments)
	}
}

// Rows the TypeScript sync wrote: attachments as JSON text, or NULL.
func TestAssignmentDetailsWrittenByTheOldVersionAreRead(t *testing.T) {
	conn := newDB(t)
	mustExec(t, conn, `INSERT INTO assignments (id, source, source_id, course, title, due_at, url, kind, description, attachments, details_at) VALUES
		(1, 'courses', '11', '数据结构', '实验三', '2026-11-20T15:59:00.000Z',
		 'https://courses.zju.edu.cn/course/778/learning-activity#/11', 'homework', '实现二叉树', '["实验指导.pdf","模板.zip"]', '2026-11-10T01:00:00.000Z'),
		(2, 'courses', '12', NULL, '没有附件', NULL, NULL, NULL, NULL, NULL, NULL)`)
	list, err := ListAssignments(conn)
	if err != nil {
		t.Fatal(err)
	}
	first := list[0]
	if first.Title != "实验三" || first.Kind == nil || *first.Kind != "homework" || first.Description == nil ||
		*first.Description != "实现二叉树" || first.URL == nil || *first.URL != "https://courses.zju.edu.cn/course/778/learning-activity#/11" {
		t.Errorf("first = %+v", first)
	}
	if want := []string{"实验指导.pdf", "模板.zip"}; !reflect.DeepEqual(first.Attachments, want) {
		t.Errorf("attachments = %v, want %v", first.Attachments, want)
	}
	if first.DueAt == nil || *first.DueAt != "2026-11-20T15:59:00.000Z" {
		t.Errorf("dueAt = %v", first.DueAt)
	}
	if second := list[1]; len(second.Attachments) != 0 || second.DueAt != nil || second.Description != nil {
		t.Errorf("second = %+v", second)
	}
}

func TestCreatingAnAssignmentStoresItsDeadlineAsUTCMilliseconds(t *testing.T) {
	conn := newDB(t)
	id, err := CreateAssignment(conn, map[string]any{
		"title":  "  读论文 ",
		"course": "  ",
		"dueAt":  "2026-11-20T23:59:00+08:00",
	})
	if err != nil {
		t.Fatal(err)
	}
	var title string
	var course, due *string
	if err := conn.QueryRow("SELECT title, course, due_at FROM assignments WHERE id = ?", id).Scan(&title, &course, &due); err != nil {
		t.Fatal(err)
	}
	if title != "读论文" || course != nil || due == nil || *due != "2026-11-20T15:59:00.000Z" {
		t.Errorf("stored %q, %v, %v", title, course, due)
	}
}

func TestCreatingAnAssignmentNeedsATitleAndAValidDeadline(t *testing.T) {
	conn := newDB(t)
	var bad *fault.Error
	if _, err := CreateAssignment(conn, map[string]any{"title": " "}); !errors.As(err, &bad) || bad.Message != "标题不能为空" {
		t.Errorf("blank title: %v", err)
	}
	if _, err := CreateAssignment(conn, map[string]any{"title": "x", "dueAt": "下周三"}); !errors.As(err, &bad) || bad.Message != "截止时间无效" {
		t.Errorf("invalid deadline: %v", err)
	}
	// An empty deadline means none.
	if _, err := CreateAssignment(conn, map[string]any{"title": "x", "dueAt": ""}); err != nil {
		t.Errorf("empty deadline: %v", err)
	}
	if n, _ := db.Count(conn, "SELECT count(*) FROM assignments WHERE due_at IS NULL"); n != 1 {
		t.Errorf("undated assignments = %d, want 1", n)
	}
}

// The old route parsed dueAt with JavaScript's Date, which also accepted
// "2026-11-20 23:59" as local time.
func TestDeadlineWithoutSecondsIsAcceptedAsLocalTime(t *testing.T) {
	conn := newDB(t)
	id, err := CreateAssignment(conn, map[string]any{"title": "x", "dueAt": "2026-11-20 23:59"})
	if err != nil {
		t.Fatalf("CreateAssignment: %v", err)
	}
	var due string
	if err := conn.QueryRow("SELECT due_at FROM assignments WHERE id = ?", id).Scan(&due); err != nil {
		t.Fatal(err)
	}
	// A time without an offset is in the machine's zone.
	if want := clock.ISO(time.Date(2026, 11, 20, 23, 59, 0, 0, time.Local)); due != want {
		t.Errorf("due_at = %s, want %s", due, want)
	}
}

func TestAssignmentStatusChanges(t *testing.T) {
	conn := newDB(t)
	mustExec(t, conn, `INSERT INTO assignments (id, title) VALUES (1, 'a')`)
	if err := SetAssignmentStatus(conn, 1, "done"); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := conn.QueryRow("SELECT status FROM assignments WHERE id = 1").Scan(&status); err != nil || status != "done" {
		t.Errorf("status = %q, %v", status, err)
	}

	var bad, missing *fault.Error
	if err := SetAssignmentStatus(conn, 1, "finished"); !errors.As(err, &bad) || bad.Message != "需要有效的作业编号和状态" {
		t.Errorf("unknown status: %v", err)
	}
	if err := SetAssignmentStatus(conn, 9, "open"); !errors.As(err, &missing) || missing.Status != 404 || missing.Message != "作业不存在" {
		t.Errorf("missing assignment: %v", err)
	}
}

func TestOnlyUserAddedAssignmentsCanBeDeleted(t *testing.T) {
	conn := newDB(t)
	mustExec(t, conn, `INSERT INTO assignments (id, source, source_id, title) VALUES
		(1, 'manual', NULL, '自己加的'), (2, 'courses', '42', '平台上的')`)

	if err := DeleteAssignment(conn, 1); err != nil {
		t.Fatalf("deleting a manual item: %v", err)
	}
	var conflict *fault.Error
	if err := DeleteAssignment(conn, 2); !errors.As(err, &conflict) || conflict.Status != 409 ||
		conflict.Message != "同步来的作业不能删除，可以标记为忽略" {
		t.Errorf("deleting a synced item: %v", err)
	}
	var missing *fault.Error
	if err := DeleteAssignment(conn, 1); !errors.As(err, &missing) || missing.Status != 404 {
		t.Errorf("deleting twice: %v", err)
	}
	if n, _ := db.Count(conn, "SELECT count(*) FROM assignments"); n != 1 {
		t.Errorf("assignments left = %d, want the synced one", n)
	}
}
