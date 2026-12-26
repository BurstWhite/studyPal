package api

import (
	"net/http"
	"testing"
)

func TestAssignmentCreateAndList(t *testing.T) {
	f := newFixture(t)
	f.expect(f.do(http.MethodPost, "/api/assignments",
		`{"title":" 实验三 ","course":" 数据结构 ","dueAt":"2026-11-12T23:59:00+08:00"}`),
		http.StatusCreated, `{"id":1}`)
	f.expect(f.do(http.MethodPost, "/api/assignments", `{"title":"读论文","course":"  ","dueAt":""}`),
		http.StatusCreated, `{"id":2}`)

	f.expect(f.do(http.MethodGet, "/api/assignments", ""), http.StatusOK,
		`[{"id":1,"source":"manual","course":"数据结构","title":"实验三","status":"open","url":null,`+
			`"kind":null,"description":null,"dueAt":"2026-11-12T15:59:00.000Z","attachments":[]},`+
			`{"id":2,"source":"manual","course":null,"title":"读论文","status":"open","url":null,`+
			`"kind":null,"description":null,"dueAt":null,"attachments":[]}]`)
}

func TestAssignmentCreateValidation(t *testing.T) {
	f := newFixture(t)
	f.expectError(f.do(http.MethodPost, "/api/assignments", "not json"), http.StatusBadRequest, "请求内容不是有效的 JSON")
	f.expectError(f.do(http.MethodPost, "/api/assignments", "null"), http.StatusBadRequest, "请求内容不是有效的 JSON")
	f.expectError(f.do(http.MethodPost, "/api/assignments", "7"), http.StatusBadRequest, "请求内容不是有效的 JSON")
	f.expectError(f.do(http.MethodPost, "/api/assignments", "[]"), http.StatusBadRequest, "标题不能为空")
	f.expectError(f.do(http.MethodPost, "/api/assignments", `{"title":"  "}`), http.StatusBadRequest, "标题不能为空")
	f.expectError(f.do(http.MethodPost, "/api/assignments", `{"title":"a","dueAt":"tomorrow"}`), http.StatusBadRequest, "截止时间无效")
}

func TestAssignmentStatus(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO assignments (id, title) VALUES (1, 'a')`)
	f.expect(f.do(http.MethodPatch, "/api/assignments/1", `{"status":"done"}`), http.StatusOK, `{"ok":true}`)
	f.expect(f.do(http.MethodGet, "/api/assignments", ""), http.StatusOK,
		`[{"id":1,"source":"manual","course":null,"title":"a","status":"done","url":null,`+
			`"kind":null,"description":null,"dueAt":null,"attachments":[]}]`)

	f.expectError(f.do(http.MethodPatch, "/api/assignments/1", `{"status":"gone"}`), http.StatusBadRequest,
		"需要有效的作业编号和状态")
	f.expectError(f.do(http.MethodPatch, "/api/assignments/1", `{}`), http.StatusBadRequest, "需要有效的作业编号和状态")
	f.expectError(f.do(http.MethodPatch, "/api/assignments/1", "not json"), http.StatusBadRequest, "需要有效的作业编号和状态")
	f.expectError(f.do(http.MethodPatch, "/api/assignments/abc", `{"status":"done"}`), http.StatusBadRequest,
		"需要有效的作业编号和状态")
	f.expectError(f.do(http.MethodPatch, "/api/assignments/9", `{"status":"done"}`), http.StatusNotFound, "作业不存在")
}

func TestAssignmentDelete(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO assignments (id, source, source_id, title) VALUES (1, 'manual', NULL, 'mine'), (2, 'courses', '42', 'theirs')`)
	f.expectError(f.do(http.MethodDelete, "/api/assignments/abc", ""), http.StatusBadRequest, "无效的作业编号")
	f.expectError(f.do(http.MethodDelete, "/api/assignments/9", ""), http.StatusNotFound, "作业不存在")
	f.expectError(f.do(http.MethodDelete, "/api/assignments/2", ""), http.StatusConflict,
		"同步来的作业不能删除，可以标记为忽略")
	f.expect(f.do(http.MethodDelete, "/api/assignments/1", ""), http.StatusOK, `{"ok":true}`)
	f.expectError(f.do(http.MethodDelete, "/api/assignments/1", ""), http.StatusNotFound, "作业不存在")
}

func TestOpenExternalOnlyOpensZJUPages(t *testing.T) {
	f := newFixture(t)
	f.expect(f.do(http.MethodPost, "/api/open-external", `{"url":"https://courses.zju.edu.cn/course/1"}`),
		http.StatusOK, `{"ok":true}`)
	if len(f.host.opened) != 1 || f.host.opened[0] != "https://courses.zju.edu.cn/course/1" {
		t.Fatalf("opened %v", f.host.opened)
	}
	for _, body := range []string{
		``,
		`{}`,
		`{"url":"http://zju.edu.cn/"}`,
		`{"url":"https://zju.edu.cn.example.com/"}`,
		`{"url":"https://example.com/zju.edu.cn"}`,
		`{"url":42}`,
	} {
		f.expectError(f.do(http.MethodPost, "/api/open-external", body), http.StatusBadRequest, "只能打开浙大站点的链接")
	}

	f.host.openError = true
	f.expectError(f.do(http.MethodPost, "/api/open-external", `{"url":"https://zju.edu.cn/"}`),
		http.StatusInternalServerError, "无法打开浏览器")
}
