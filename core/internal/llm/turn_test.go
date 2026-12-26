package llm

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// recorder collects the events a turn emits.
type recorder struct {
	mu     sync.Mutex
	events []Event
}

func (r *recorder) emit(e Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
}

func (r *recorder) list() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Event(nil), r.events...)
}

// types lists the event types in order.
func (r *recorder) types() []string {
	var out []string
	for _, e := range r.list() {
		out = append(out, e.Type)
	}
	return out
}

// newChat creates a provider of the given kind and a chat that uses it.
func newChat(t *testing.T, s *Service, in ProviderInput) int64 {
	t.Helper()
	id, err := s.CreateProvider(in)
	if err != nil {
		t.Fatal(err)
	}
	chat, err := s.CreateChat(context.Background(), &id, nil)
	if err != nil {
		t.Fatal(err)
	}
	return chat.ID
}

// runOnce sends text to a chat and runs the turn to its end.
func runOnce(t *testing.T, s *Service, chatID int64, text string, emit func(Event)) {
	t.Helper()
	run, err := s.StartTurn(chatID, text)
	if err != nil {
		t.Fatal(err)
	}
	run(context.Background(), emit)
}

const tomorrowFrom = `{"from":"2026-11-10T00:00:00+08:00","to":"2026-11-11T00:00:00+08:00"}`

func TestAnthropicTurnRunsReadThenApprovedWrite(t *testing.T) {
	transport, q := newScripted(
		sseReply(anthropicSSE([]sseBlock{{toolID: "toolu_1", toolName: "list_events", toolJSON: tomorrowFrom}}, "tool_use")),
		sseReply(anthropicSSE([]sseBlock{{toolID: "toolu_2", toolName: "create_event",
			toolJSON: `{"title":"复习","starts_at":"2026-11-10T19:00:00+08:00","ends_at":"2026-11-10T20:00:00+08:00"}`}}, "tool_use")),
		sseReply(anthropicSSE([]sseBlock{{text: "已经安排好了。"}}, "end_turn")),
	)
	s, conn, changes := newTestService(t, transport)
	chat := newChat(t, s, ProviderInput{Name: "Claude", Kind: kindAnthropic, Model: "claude-opus-5-5", APIKey: "sk-test"})

	var rec recorder
	runOnce(t, s, chat, "明天安排什么", func(e Event) {
		rec.emit(e)
		if e.Type == "tool_call" && e.NeedsApproval {
			if err := s.Approve(e.ID, true); err != nil {
				t.Errorf("approve: %v", err)
			}
		}
	})

	// The reply streams in pieces, so the text events repeat.
	want := []string{"tool_call", "tool_result", "tool_call", "tool_result", "text", "text", "done"}
	if got := rec.types(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("event types = %v, want %v", got, want)
	}
	var reply strings.Builder
	for _, e := range rec.list() {
		if e.Type == "text" {
			reply.WriteString(e.Delta)
		}
	}
	if reply.String() != "已经安排好了。" {
		t.Errorf("reply = %q", reply.String())
	}
	if events := rec.list(); events[0].NeedsApproval || !events[2].NeedsApproval {
		t.Errorf("only the write should need approval: %+v", events)
	}
	if changes.Load() != 1 {
		t.Errorf("changed called %d times, want 1 (the write changed the schedule)", changes.Load())
	}
	var count int
	if err := conn.QueryRow("SELECT count(*) FROM events WHERE title = '复习'").Scan(&count); err != nil || count != 1 {
		t.Errorf("the approved event was not created (count %d, err %v)", count, err)
	}

	requests := q.requests()
	if len(requests) != 3 {
		t.Fatalf("got %d requests, want 3", len(requests))
	}
	if !strings.Contains(string(requests[1].body), `"tool_use_id":"toolu_1"`) {
		t.Errorf("the second request does not return the first tool result")
	}
	detail, err := s.GetChat(chat)
	if err != nil {
		t.Fatal(err)
	}
	// A tool call and its result show as one item.
	if len(detail.Items) != 4 {
		t.Errorf("stored items = %d, want 4 (user, read, write, reply)", len(detail.Items))
	}
}

func TestDeclinedWriteIsNotRun(t *testing.T) {
	transport, q := newScripted(
		sseReply(anthropicSSE([]sseBlock{{toolID: "toolu_1", toolName: "create_event",
			toolJSON: `{"title":"不要","starts_at":"2026-11-10T19:00:00+08:00","ends_at":"2026-11-10T20:00:00+08:00"}`}}, "tool_use")),
		sseReply(anthropicSSE([]sseBlock{{text: "好的，不添加。"}}, "end_turn")),
	)
	s, conn, changes := newTestService(t, transport)
	chat := newChat(t, s, ProviderInput{Name: "Claude", Kind: kindAnthropic, Model: "claude-opus-5-5", APIKey: "sk-test"})

	var rec recorder
	runOnce(t, s, chat, "加一个日程", func(e Event) {
		rec.emit(e)
		if e.Type == "tool_call" {
			if err := s.Approve(e.ID, false); err != nil {
				t.Errorf("decline: %v", err)
			}
		}
	})

	events := rec.list()
	var declined bool
	for _, e := range events {
		if e.Type == "tool_result" && e.Declined && !e.OK {
			declined = true
		}
	}
	if !declined {
		t.Errorf("no declined tool_result in %v", rec.types())
	}
	if changes.Load() != 0 {
		t.Error("a declined write must not change the schedule")
	}
	var count int
	if err := conn.QueryRow("SELECT count(*) FROM events WHERE title = '不要'").Scan(&count); err != nil || count != 0 {
		t.Errorf("declined event was created (count %d, err %v)", count, err)
	}
	if !strings.Contains(string(q.requests()[1].body), declinedMessage) {
		t.Error("the model was not told the write was declined")
	}
}

func TestApproveWithoutAWaitingWriteFails(t *testing.T) {
	s, _, _ := newTestService(t, nil)
	err := s.Approve("toolu_missing", true)
	var f *fault.Error
	if !errors.As(err, &f) || f.Status != 404 {
		t.Fatalf("got %v, want a not-found error", err)
	}
}

func TestCancelStoresNothingAndFreesTheChat(t *testing.T) {
	partial := strings.Join([]string{
		`event: message_start`, `data: {"type":"message_start","message":{"id":"m","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":1}}}`, ``,
		`event: content_block_start`, `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`, ``,
		`event: content_block_delta`, `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"你好"}}`, ``, ``,
	}, "\n")
	transport, _ := newScripted(reply{status: http.StatusOK, body: partial, sse: true, hold: true})
	s, _, _ := newTestService(t, transport)
	chat := newChat(t, s, ProviderInput{Name: "Claude", Kind: kindAnthropic, Model: "claude-opus-5-5", APIKey: "sk-test"})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	firstText := make(chan struct{})
	var once sync.Once
	run, err := s.StartTurn(chat, "你好")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		run(ctx, func(e Event) {
			if e.Type == "text" {
				once.Do(func() { close(firstText) })
			}
		})
	}()
	select {
	case <-firstText:
	case <-time.After(5 * time.Second):
		t.Fatal("no text arrived")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("turn did not stop after cancel")
	}

	detail, err := s.GetChat(chat)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Items) != 0 {
		t.Errorf("a cancelled turn stored %d items", len(detail.Items))
	}
	if _, err := s.StartTurn(chat, "再来一次"); err != nil {
		t.Errorf("the chat should be free after cancel: %v", err)
	}
}

func TestSecondMessageWhileRunningIsRefused(t *testing.T) {
	transport, _ := newScripted(reply{status: http.StatusOK, body: "", sse: true, hold: true})
	s, _, _ := newTestService(t, transport)
	chat := newChat(t, s, ProviderInput{Name: "Claude", Kind: kindAnthropic, Model: "claude-opus-5-5", APIKey: "sk-test"})

	if _, err := s.StartTurn(chat, "第一条"); err != nil {
		t.Fatal(err)
	}
	_, err := s.StartTurn(chat, "第二条")
	var f *fault.Error
	if !errors.As(err, &f) || f.Status != 409 || f.Message != "上一条消息还在处理中" {
		t.Fatalf("got %v, want the busy conflict", err)
	}
}

func TestEmptyMessageIsRefused(t *testing.T) {
	s, _, _ := newTestService(t, nil)
	chat := newChat(t, s, ProviderInput{Name: "Claude", Kind: kindAnthropic, Model: "claude-opus-5-5", APIKey: "sk-test"})
	if _, err := s.StartTurn(chat, "   "); err == nil {
		t.Fatal("a blank message was accepted")
	}
}

func TestOpenAITurnAssemblesToolCallsAndReplaysReasoning(t *testing.T) {
	first := openAISSE([]any{
		map[string]any{"role": "assistant", "reasoning_content": "先查一下明天的安排"},
		map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "call_1", "type": "function",
			"function": map[string]any{"name": "list_events", "arguments": `{"from":"2026-11-10T00:00:00+08:00",`}}}},
		map[string]any{"tool_calls": []any{map[string]any{"index": 0,
			"function": map[string]any{"arguments": `"to":"2026-11-11T00:00:00+08:00"}`}}}},
	}, "tool_calls")
	second := openAISSE([]any{map[string]any{"content": "明天有数据结构。"}}, "stop")
	baseURL, q := newServer(t, sseReply(first), sseReply(second))

	s, _, _ := newTestService(t, nil)
	chat := newChat(t, s, ProviderInput{Name: "DeepSeek", Kind: kindDeepSeek, BaseURL: baseURL, Model: "deepseek-chat", APIKey: "sk-test"})

	var rec recorder
	runOnce(t, s, chat, "明天安排", rec.emit)

	want := []string{"thinking", "tool_call", "tool_result", "text", "done"}
	if got := rec.types(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("event types = %v, want %v", got, want)
	}
	requests := q.requests()
	if len(requests) != 2 {
		t.Fatalf("got %d requests, want 2", len(requests))
	}
	if got := requests[0].header.Get("Authorization"); got != "Bearer sk-test" {
		t.Errorf("Authorization = %q", got)
	}
	messages := decode(t, requests[1].body)["messages"].([]any)
	var sawReasoning, sawToolResult bool
	for _, m := range messages {
		msg := m.(map[string]any)
		if msg["role"] == "assistant" && msg["reasoning_content"] == "先查一下明天的安排" {
			sawReasoning = true
		}
		if msg["role"] == "tool" && msg["tool_call_id"] == "call_1" {
			sawToolResult = true
		}
	}
	if !sawReasoning {
		t.Error("DeepSeek reasoning was not sent back on the tool loop request")
	}
	if !sawToolResult {
		t.Error("the tool result was not sent back with its call id")
	}
}

func TestOpenAIHTTPErrorBecomesAReadableMessage(t *testing.T) {
	baseURL, _ := newServer(t, jsonReply(http.StatusUnauthorized, `{"error":{"message":"invalid key"}}`))
	s, _, _ := newTestService(t, nil)
	chat := newChat(t, s, ProviderInput{Name: "Custom", Kind: kindOpenAICompatible, BaseURL: baseURL, Model: "m", APIKey: "sk-test"})

	var rec recorder
	runOnce(t, s, chat, "你好", rec.emit)
	events := rec.list()
	if len(events) != 1 || events[0].Type != "error" {
		t.Fatalf("events = %+v", events)
	}
	if want := "API key 无效，请在设置里检查。"; events[0].Message != want {
		t.Errorf("message = %q, want %q", events[0].Message, want)
	}
}

func TestCustomEndpointGetsNoBetaFeatures(t *testing.T) {
	baseURL, q := newServer(t, sseReply(anthropicSSE([]sseBlock{{text: "好"}}, "end_turn")))
	s, _, _ := newTestService(t, nil)
	chat := newChat(t, s, ProviderInput{Name: "Proxy", Kind: kindAnthropic, BaseURL: baseURL, Model: "claude-opus-5-5", APIKey: "sk-test"})

	runOnce(t, s, chat, "你好", (&recorder{}).emit)
	request := q.requests()[0]
	if request.header.Get("anthropic-beta") != "" {
		t.Errorf("a custom endpoint got beta headers: %q", request.header.Get("anthropic-beta"))
	}
	if strings.Contains(string(request.body), "fallbacks") || strings.Contains(string(request.body), "eager_input_streaming") {
		t.Errorf("a custom endpoint got official-only fields: %s", request.body)
	}
}
