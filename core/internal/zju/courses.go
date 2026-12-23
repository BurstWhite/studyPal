package zju

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/BurstWhite/studyPal/core/internal/clock"
)

// 学在浙大 (courses.zju.edu.cn): pending coursework.
const (
	coursesEntry = "https://courses.zju.edu.cn/user/index"
	todosURL     = "https://courses.zju.edu.cn/api/todos"
)

type todo struct {
	id, title         string
	course, kind, url *string
	dueAt             *string // an instant, or nil without a deadline
}

const maxDescription = 4000

type replacement struct {
	pattern *regexp.Regexp
	with    string
}

var plainText = []replacement{
	{regexp.MustCompile(`(?is)<script\b.*?</script>|<style\b.*?</style>`), ""},
	{regexp.MustCompile(`(?i)<br\s*/?>`), "\n"},
	{regexp.MustCompile(`(?i)</(p|div|li|h[1-6]|tr)>`), "\n"},
	{regexp.MustCompile(`(?i)<li\b[^>]*>`), "- "},
	{anyTag, ""},
	{regexp.MustCompile(`&nbsp;`), " "},
	{regexp.MustCompile(`&lt;`), "<"},
	{regexp.MustCompile(`&gt;`), ">"},
	{regexp.MustCompile(`&quot;`), `"`},
	{regexp.MustCompile(`&#39;`), "'"},
	{regexp.MustCompile(`&amp;`), "&"},
	{regexp.MustCompile(`[ \t]+`), " "},
	{regexp.MustCompile(` *\n *`), "\n"},
	{regexp.MustCompile(`\n{3,}`), "\n\n"},
}

// htmlToText reduces the platform's rich text to readable plain text.
func htmlToText(text string) string {
	for _, step := range plainText {
		text = step.pattern.ReplaceAllString(text, step.with)
	}
	text = strings.TrimFunc(text, func(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' })
	if runes := []rune(text); len(runes) > maxDescription {
		return string(runes[:maxDescription]) + "…"
	}
	return text
}

// parseActivity reads the description and attachment names of an activity.
func parseActivity(payload any) (description string, attachments []string) {
	activity, _ := payload.(map[string]any)
	data, _ := activity["data"].(map[string]any)
	attachments = []string{}
	for _, value := range []any{data["description"], activity["description"]} {
		if text, _ := value.(string); strings.TrimSpace(text) != "" {
			description = htmlToText(text)
			break
		}
	}
	uploads, _ := activity["uploads"].([]any)
	for _, raw := range uploads {
		upload, _ := raw.(map[string]any)
		if name, _ := upload["name"].(string); name != "" {
			attachments = append(attachments, name)
		}
	}
	return description, attachments
}

func (s *Session) fetchActivity(id string) (string, []string, error) {
	result, err := s.request("https://courses.zju.edu.cn/api/activities/"+url.PathEscape(id), nil,
		map[string]string{"Accept": "application/json"})
	if err != nil {
		return "", nil, err
	}
	if !result.ok() {
		return "", nil, fmt.Errorf("学在浙大作业详情接口返回 HTTP %d", result.status)
	}
	var payload any
	if json.Unmarshal(result.body, &payload) != nil {
		return "", nil, errors.New("学在浙大作业详情接口返回的不是 JSON")
	}
	description, attachments := parseActivity(payload)
	return description, attachments, nil
}

// coursesLogin walks the redirect chain until courses issues a session.
func (s *Session) coursesLogin() error {
	result, err := s.follow(coursesEntry)
	if err != nil {
		return err
	}
	if !result.ok() || result.url.Hostname() != "courses.zju.edu.cn" || !s.jar.has("session", todosURL) {
		return errors.New("学在浙大登录失败：统一身份认证凭据无效")
	}
	return nil
}

func nonEmpty(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

// parseTodos extracts the student's own to-dos.
func parseTodos(payload any) ([]todo, error) {
	object, _ := payload.(map[string]any)
	list, ok := object["todo_list"].([]any)
	if !ok {
		return nil, errors.New("学在浙大作业接口缺少 todo_list")
	}
	var todos []todo
	for _, raw := range list {
		item, _ := raw.(map[string]any)
		id := record(item).text("id")
		// Teaching assistants also get grading tasks here; keep student work only.
		if item["is_student"] != true || id == "" {
			continue
		}
		title, _ := item["title"].(string)
		if title == "" {
			title = "未命名作业"
		}
		kind, _ := item["type"].(string)
		t := todo{id: id, title: title, kind: nonEmpty(kind)}
		if course, ok := item["course_name"].(string); ok {
			t.course = &course
		}
		if end, _ := item["end_time"].(string); end != "" {
			if at, err := clock.Parse(end); err == nil {
				t.dueAt = nonEmpty(clock.ISO(at))
			}
		}
		if course := record(item).text("course_id"); course != "" {
			t.url = nonEmpty(fmt.Sprintf("https://courses.zju.edu.cn/course/%s/learning-activity#/%s",
				url.PathEscape(course), url.PathEscape(id)))
		}
		todos = append(todos, t)
	}
	return todos, nil
}

func (s *Session) fetchTodos() ([]todo, error) {
	result, err := s.request(todosURL, nil, map[string]string{"Accept": "application/json"})
	if err != nil {
		return nil, err
	}
	if result.rejected() {
		return nil, errors.New("学在浙大登录态已失效")
	}
	if !result.ok() {
		return nil, fmt.Errorf("学在浙大作业接口返回 HTTP %d", result.status)
	}
	var payload any
	if json.Unmarshal(result.body, &payload) != nil {
		return nil, errors.New("学在浙大作业接口返回的不是 JSON，登录态可能已失效")
	}
	return parseTodos(payload)
}
