package api

import (
	"net/http"
	"strings"
	"testing"
)

// seedStudy is the schedule the old study route tests used.
func seedStudy(f *fixture) {
	f.exec(`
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
			(4, NULL, '背单词', '2026-11-15T22:00:00+08:00', '2026-11-15T22:30:00+08:00', 30, 0);
	`)
}

func TestStudyBlockList(t *testing.T) {
	f := newFixture(t)
	seedStudy(f)
	f.expect(f.do(http.MethodGet, "/api/study-blocks?from=2026-11-09T00:00:00%2B08:00&to=2026-11-16T00:00:00%2B08:00", ""),
		http.StatusOK,
		`[{"id":1,"assignmentId":1,"assignmentTitle":"实验三","course":"数据结构","title":"写实验三（上）",`+
			`"start":"2026-11-09T11:00:00.000Z","end":"2026-11-09T13:00:00.000Z","minutes":120,"done":true},`+
			`{"id":2,"assignmentId":1,"assignmentTitle":"实验三","course":"数据结构","title":"写实验三（下）",`+
			`"start":"2026-11-11T11:00:00.000Z","end":"2026-11-11T12:30:00.000Z","minutes":90,"done":false},`+
			`{"id":4,"assignmentId":null,"assignmentTitle":null,"course":null,"title":"背单词",`+
			`"start":"2026-11-15T14:00:00.000Z","end":"2026-11-15T14:30:00.000Z","minutes":30,"done":false}]`)

	f.expectError(f.do(http.MethodGet, "/api/study-blocks", ""), http.StatusBadRequest, "需要有效的 from 和 to 时间参数")
	f.expectError(f.do(http.MethodGet, "/api/study-blocks?from=2026-11-09T00:00:00%2B08:00&to=2026-11-09T00:00:00%2B08:00", ""),
		http.StatusBadRequest, "需要有效的 from 和 to 时间参数")
}

func TestStudyBlockChanges(t *testing.T) {
	f := newFixture(t)
	seedStudy(f)

	f.expect(f.do(http.MethodPatch, "/api/study-blocks/2", `{"done":true}`), http.StatusOK, `{"ok":true}`)
	f.expect(f.do(http.MethodPatch, "/api/study-blocks/2", `{"title":" 新标题 ","startsAt":"2026-11-12T10:00:00+08:00","endsAt":"2026-11-12T10:45:00+08:00"}`),
		http.StatusOK, `{"ok":true}`)
	var title, starts string
	var minutes int
	if err := f.conn.QueryRow("SELECT title, starts_at, estimated_minutes FROM study_blocks WHERE id = 2").
		Scan(&title, &starts, &minutes); err != nil {
		t.Fatal(err)
	}
	if title != "新标题" || starts != "2026-11-12T10:00:00+08:00" || minutes != 45 {
		t.Fatalf("after change: %q %q %d", title, starts, minutes)
	}

	f.expectError(f.do(http.MethodPatch, "/api/study-blocks/2", `{"done":"yes"}`), http.StatusBadRequest, "done 必须是布尔值")
	f.expectError(f.do(http.MethodPatch, "/api/study-blocks/2", `{"title":" "}`), http.StatusBadRequest, "标题不能为空")
	f.expectError(f.do(http.MethodPatch, "/api/study-blocks/2", `{"startsAt":"2026-11-11T19:00:00+08:00"}`),
		http.StatusBadRequest, "需要同时提供有效的开始和结束时间")
	f.expectError(f.do(http.MethodPatch, "/api/study-blocks/2", `{"startsAt":"2026-11-11T20:00:00+08:00","endsAt":"2026-11-11T19:00:00+08:00"}`),
		http.StatusBadRequest, "结束时间必须晚于开始时间")
	f.expectError(f.do(http.MethodPatch, "/api/study-blocks/2", `{}`), http.StatusBadRequest, "没有要修改的内容")
	f.expectError(f.do(http.MethodPatch, "/api/study-blocks/2", "not json"), http.StatusBadRequest, "没有要修改的内容")
	f.expectError(f.do(http.MethodPatch, "/api/study-blocks/2", `[1]`), http.StatusBadRequest, "没有要修改的内容")
	// The body is checked before the block is looked up.
	f.expectError(f.do(http.MethodPatch, "/api/study-blocks/99", `{}`), http.StatusBadRequest, "没有要修改的内容")
	f.expectError(f.do(http.MethodPatch, "/api/study-blocks/99", `{"done":true}`), http.StatusNotFound, "学习块不存在")
	f.expectError(f.do(http.MethodPatch, "/api/study-blocks/abc", `{"done":true}`), http.StatusBadRequest, "无效的学习块编号")
}

func TestStudyBlockDelete(t *testing.T) {
	f := newFixture(t)
	seedStudy(f)
	f.expectError(f.do(http.MethodDelete, "/api/study-blocks/abc", ""), http.StatusBadRequest, "无效的学习块编号")
	f.expect(f.do(http.MethodDelete, "/api/study-blocks/4", ""), http.StatusOK, `{"ok":true}`)
	f.expectError(f.do(http.MethodDelete, "/api/study-blocks/4", ""), http.StatusNotFound, "学习块不存在")
}

func TestProgressOfAnEmptyDatabase(t *testing.T) {
	f := newFixture(t)
	response := f.do(http.MethodGet, "/api/progress", "")
	if response.Code != http.StatusOK {
		t.Fatalf("status %d: %s", response.Code, response.Body)
	}
	const tail = `,"blocks":0,"blocksDone":0,"minutes":0,"minutesDone":0},"courses":[],"overdue":[],"upcoming":[]}`
	body := response.Body.String()
	if len(body) < len(tail) || body[len(body)-len(tail):] != tail {
		t.Fatalf("progress %s does not end with %s", body, tail)
	}
}

// The week and the deadlines depend on the day the test runs, so only the
// course summary, which does not, is compared exactly.
func TestProgressGroupsByCourse(t *testing.T) {
	f := newFixture(t)
	seedStudy(f)
	body := f.do(http.MethodGet, "/api/progress", "").Body.String()
	const start = `"courses":`
	const end = `,"overdue":`
	from := strings.Index(body, start)
	to := strings.Index(body, end)
	if from < 0 || to < from {
		t.Fatalf("no courses in %s", body)
	}
	want := `"courses":[{"course":"数据结构","openAssignments":2,"blocks":2,"blocksDone":1},` +
		`{"course":"大学物理","openAssignments":1,"blocks":1,"blocksDone":0},` +
		`{"course":"未归类","openAssignments":1,"blocks":0,"blocksDone":0}]`
	if got := body[from:to]; got != want {
		t.Fatalf("courses\n%s\nwant\n%s", got, want)
	}
}
