package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeModel is a service speaking the chat-completions protocol. It answers
// each chat request with the next of its streamed replies.
type fakeModel struct {
	*httptest.Server
	mu       sync.Mutex
	replies  []string
	requests []string
	paths    []string
}

func newFakeModel(t *testing.T, replies ...string) *fakeModel {
	m := &fakeModel{replies: replies}
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.paths = append(m.paths, r.URL.Path)
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"zeta"},{"id":"alpha"},{"id":"text-embedding-3"}]}`)
			return
		}
		m.requests = append(m.requests, string(body))
		if len(m.replies) == 0 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		io.WriteString(w, m.replies[0])
		m.replies = m.replies[1:]
	}))
	t.Cleanup(m.Close)
	return m
}

func textReply(text string) string {
	return fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", quote(text))
}

func toolReply(id, name, arguments string) string {
	return fmt.Sprintf(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":%s,"function":{"name":%s,"arguments":%s}}]},"finish_reason":"tool_calls"}]}`+"\n\ndata: [DONE]\n\n",
		quote(id), quote(name), quote(arguments))
}

// addProvider saves the fake service. Its Base URL ends in a slash, as people
// tend to paste it.
func (f *fixture) addProvider(m *fakeModel) {
	f.t.Helper()
	f.expect(f.do("POST", "/api/providers", `{"kind":"openai-compatible","name":"测试","baseUrl":"`+m.URL+`/v1/","apiKey":" sk-test "}`),
		http.StatusCreated, `{"id":1}`)
}

func TestProviderRoutes(t *testing.T) {
	f, m := newFixture(t), newFakeModel(t, "{\"choices\":[{\"message\":{\"content\":\"OK\"}}]}")
	f.expect(f.do("GET", "/api/providers", ""), http.StatusOK, `[]`)
	f.expectError(f.do("POST", "/api/providers", `{"kind":"openai-compatible","baseUrl":"https://x.example"}`), http.StatusBadRequest, "请填写 API key")
	f.addProvider(m)
	if f.host.secrets["provider-1"] != "sk-test" {
		t.Errorf("secrets = %v", f.host.secrets)
	}
	f.expect(f.do("GET", "/api/providers", ""), http.StatusOK,
		`[{"id":1,"name":"测试","kind":"openai-compatible","baseUrl":"`+m.URL+`/v1/","model":"","isDefault":true}]`)
	f.expect(f.do("GET", "/api/models", ""), http.StatusOK, `[{"providerId":1,"models":["alpha","zeta"]}]`)
	f.expect(f.do("POST", "/api/providers/models", `{"kind":"openai-compatible","baseUrl":"`+m.URL+`/v1","apiKey":"k"}`),
		http.StatusOK, `["alpha","zeta"]`)

	var tested struct {
		OK           bool
		Model, Reply string
	}
	response := f.do("POST", "/api/providers/1/test", "")
	if json.Unmarshal(response.Body.Bytes(), &tested); !tested.OK || tested.Model != "alpha" || tested.Reply != "OK" {
		t.Errorf("test = %d %s", response.Code, response.Body)
	}

	f.expect(f.do("PUT", "/api/providers/1", `{"kind":"openai-compatible","name":"改名","baseUrl":"`+m.URL+`/v1"}`), http.StatusOK, `{"ok":true}`)
	if f.host.secrets["provider-1"] != "sk-test" {
		t.Error("an update without a key dropped the stored one")
	}
	f.expect(f.do("POST", "/api/providers/1/default", ""), http.StatusOK, `{"ok":true}`)
	f.expectError(f.do("POST", "/api/providers/9/default", ""), http.StatusNotFound, "模型服务不存在")
	f.expectError(f.do("POST", "/api/providers/x/test", ""), http.StatusNotFound, "模型服务不存在")
	f.expectError(f.do("PUT", "/api/providers/x", `{}`), http.StatusBadRequest, "无效的编号")
	f.expect(f.do("DELETE", "/api/providers/1", ""), http.StatusOK, `{"ok":true}`)
	f.expectError(f.do("DELETE", "/api/providers/1", ""), http.StatusNotFound, "模型服务不存在")
	if len(f.host.secrets) != 0 {
		t.Errorf("secrets left behind: %v", f.host.secrets)
	}
}

func TestChatRoutes(t *testing.T) {
	f, m := newFixture(t), newFakeModel(t)
	f.expect(f.do("GET", "/api/chats", ""), http.StatusOK, `[]`)
	f.expectError(f.do("POST", "/api/chats", `{}`), http.StatusBadRequest, "请先选择一个模型服务")
	f.addProvider(m)
	f.expect(f.do("POST", "/api/chats", `{"providerId":1}`), http.StatusCreated, `{"id":1}`)
	f.exec("UPDATE chats SET updated_at = '2026-11-10 01:00:00'")
	chat := `{"id":1,"title":"","providerId":1,"kind":"openai-compatible","model":"alpha","updatedAt":"2026-11-10 01:00:00"}`
	f.expect(f.do("GET", "/api/chats", ""), http.StatusOK, `[`+chat+`]`)
	f.expect(f.do("GET", "/api/chats/1", ""), http.StatusOK, `{"chat":`+chat+`,"items":[]}`)
	f.expect(f.do("PATCH", "/api/chats/1", `{"providerId":1,"model":"zeta"}`), http.StatusOK,
		`{"chat":`+strings.Replace(chat, "alpha", "zeta", 1)+`}`)
	f.expectError(f.do("PATCH", "/api/chats/1", `{"providerId":7}`), http.StatusNotFound, "模型服务不存在")

	for _, path := range []string{"/api/chats/2", "/api/chats/x"} {
		f.expectError(f.do("GET", path, ""), http.StatusNotFound, "对话不存在")
		f.expectError(f.do("DELETE", path, ""), http.StatusNotFound, "对话不存在")
		f.expectError(f.do("POST", path+"/messages", `{"text":"你好"}`), http.StatusNotFound, "对话不存在")
	}
	f.expectError(f.do("POST", "/api/chats/1/messages", `{"text":"  "}`), http.StatusBadRequest, "消息不能为空")
	f.expectError(f.do("POST", "/api/chat-approvals/x", `{}`), http.StatusBadRequest, "需要 approve 字段")
	f.expectError(f.do("POST", "/api/chat-approvals/x", `{"approve":true}`), http.StatusNotFound, "这次操作已经不在等待确认")
	f.expect(f.do("DELETE", "/api/chats/1", ""), http.StatusOK, `{"ok":true}`)
}

// A message whose reply asks for a write: the stream announces it, waits for
// the user's answer, and goes on.
func TestMessageStreamWaitsForApproval(t *testing.T) {
	f := newFixture(t)
	m := newFakeModel(t,
		toolReply("call_1", "create_event", `{"title":"组会","starts_at":"2026-11-10T14:00:00+08:00","ends_at":"2026-11-10T15:00:00+08:00"}`),
		textReply("加好了 <b>"))
	f.addProvider(m)
	f.expect(f.do("POST", "/api/chats", `{"providerId":1}`), http.StatusCreated, `{"id":1}`)

	server := httptest.NewServer(f.handler)
	defer server.Close()
	response, err := http.Post(server.URL+"/api/chats/1/messages", "application/json", strings.NewReader(`{"text":"加个组会"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if got := response.Header.Get("Content-Type"); got != "text/event-stream; charset=utf-8" {
		t.Errorf("content type = %q", got)
	}
	events := make(chan string)
	go func() {
		defer close(events)
		lines := bufio.NewScanner(response.Body)
		for lines.Scan() {
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				events <- data
			}
		}
	}()
	next := func(want string) {
		t.Helper()
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("event\n%s\nwant\n%s", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no event; want %s", want)
		}
	}
	input := `{"title":"组会","starts_at":"2026-11-10T14:00:00+08:00","ends_at":"2026-11-10T15:00:00+08:00"}`
	next(`{"type":"tool_call","id":"call_1","name":"create_event","input":` + input + `,"needsApproval":true}`)
	f.expectError(f.do("POST", "/api/chats/1/messages", `{"text":"还在吗"}`), http.StatusConflict, "上一条消息还在处理中")
	f.expect(f.do("GET", "/api/events?from=2026-11-10T00:00:00Z&to=2026-11-11T00:00:00Z", ""), http.StatusOK, `[]`)
	f.expect(f.do("POST", "/api/chat-approvals/call_1", `{"approve":true}`), http.StatusOK, `{"ok":true}`)
	next(`{"type":"tool_result","id":"call_1","ok":true}`)
	next(`{"type":"text","delta":"加好了 <b>"}`)
	next(`{"type":"done","items":[{"type":"user","text":"加个组会"},` +
		`{"type":"tool","id":"call_1","name":"create_event","input":` + input + `,"result":{"ok":true,"content":"{\"created_event_id\":1}"}},` +
		`{"type":"assistant","text":"加好了 <b>"}]}`)
	if extra, open := <-events; open {
		t.Errorf("event after done: %s", extra)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	for _, path := range m.paths {
		if path != "/v1/models" && path != "/v1/chat/completions" {
			t.Errorf("requested %s", path)
		}
	}
}
