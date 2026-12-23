package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// sampleIDs is a list of ids in the order Bun's localeCompare puts them.
var sampleIDs = []string{
	"a_b", "a-b", "a1", "A2", "ab", "claude-haiku-5-5", "claude-opus-5-5",
	"deepseek-chat", "deepseek-flash", "deepseek-v4-pro", "glm-5.3", "gpt-4-turbo",
	"gpt-4o", "gpt-6", "kimi-k3", "Llama-3.1", "llama3", "o1", "o1-mini",
	"qwen-max", "Qwen2.5-72B",
}

// modelsReply lists the given ids in the OpenAI-compatible shape.
func modelsReply(ids ...string) reply {
	data := make([]map[string]string, 0, len(ids))
	for _, id := range ids {
		data = append(data, map[string]string{"id": id})
	}
	body, _ := json.Marshal(map[string]any{"data": data})
	return jsonReply(http.StatusOK, string(body))
}

func TestOpenAIListsDropNonChatModelsAndSortLikeTheBrowser(t *testing.T) {
	// The unsorted list also holds models that cannot chat.
	shuffled := []string{"text-embedding-3", "Qwen2.5-72B", "whisper-1", "o1", "llama3", "a_b", "dall-e-3",
		"Llama-3.1", "tts-1", "gpt-4o", "A2", "deepseek-flash", "ab", "kimi-k3", "a1", "o1-mini", "glm-5.3",
		"claude-opus-5-5", "gpt-6", "qwen-max", "deepseek-chat", "deepseek-v4-pro", "gpt-4-turbo", "a-b", "claude-haiku-5-5"}
	baseURL, _ := newServer(t, modelsReply(shuffled...))
	s, _, _ := newTestService(t, nil)

	got, err := s.FetchModels(context.Background(), string(kindOpenAICompatible), baseURL, "sk-test")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "|") != strings.Join(sampleIDs, "|") {
		t.Errorf("models = %v\nwant    %v", got, sampleIDs)
	}
}

func TestOpenCodeListsCarryClientHeaders(t *testing.T) {
	baseURL, q := newServer(t, modelsReply("m1"))
	s, _, _ := newTestService(t, nil)
	if _, err := s.FetchModels(context.Background(), string(kindOpenCode), baseURL, "sk-o"); err != nil {
		t.Fatal(err)
	}
	header := q.requests()[0].header
	if header.Get("User-Agent") != "studyPal/0.1.0" {
		t.Errorf("User-Agent = %q", header.Get("User-Agent"))
	}
	if !strings.HasPrefix(header.Get("x-opencode-session"), "ses_") {
		t.Errorf("x-opencode-session = %q", header.Get("x-opencode-session"))
	}
}

func TestAnthropicListKeepsTheServicesOrder(t *testing.T) {
	body := `{"data":[{"id":"claude-opus-5-5","type":"model","display_name":"o","created_at":"2026-01-01T00:00:00Z"},
		{"id":"claude-haiku-5-5","type":"model","display_name":"h","created_at":"2026-01-01T00:00:00Z"}],
		"has_more":false,"first_id":"claude-opus-5-5","last_id":"claude-haiku-5-5"}`
	transport, _ := newScripted(jsonReply(http.StatusOK, body))
	s, _, _ := newTestService(t, transport)

	got, err := s.FetchModels(context.Background(), string(kindAnthropic), "", "sk-test")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "claude-opus-5-5,claude-haiku-5-5" {
		t.Errorf("models = %v", got)
	}
}

func TestRejectedKeyIsExplained(t *testing.T) {
	baseURL, _ := newServer(t, jsonReply(http.StatusUnauthorized, `{"error":{"message":"bad"}}`))
	s, _, _ := newTestService(t, nil)
	_, err := s.FetchModels(context.Background(), string(kindOpenAICompatible), baseURL, "sk-bad")
	if err == nil || !strings.Contains(err.Error(), "API key 无效，请在设置里检查。") {
		t.Fatalf("got %v", err)
	}
	var f *fault.Error
	if !errors.As(err, &f) || f.Status != http.StatusBadGateway {
		t.Errorf("status = %v, want 502", err)
	}
}

func TestFetchModelsValidatesInput(t *testing.T) {
	s, _, _ := newTestService(t, nil)
	if _, err := s.FetchModels(context.Background(), "nope", "", "k"); err == nil {
		t.Error("an unknown kind was accepted")
	}
	if _, err := s.FetchModels(context.Background(), string(kindOpenAICompatible), "", "k"); err == nil {
		t.Error("a missing base URL was accepted")
	}
}

func TestConnectionReportsTheReply(t *testing.T) {
	baseURL, _ := newServer(t, jsonReply(http.StatusOK, `{"choices":[{"message":{"content":" OK "}}]}`))
	s, _, _ := newTestService(t, nil)
	result := s.TestConnection(context.Background(), ProviderInput{Kind: kindOpenAICompatible, BaseURL: baseURL, Model: "m1", APIKey: "sk"})
	if !result.OK || result.Reply != "OK" || result.Model != "m1" {
		t.Errorf("result = %+v", result)
	}
	encoded, _ := json.Marshal(result)
	if strings.Contains(string(encoded), "error") {
		t.Errorf("a passing test should not carry an error: %s", encoded)
	}
}

func TestConnectionWithoutAModelUsesTheFirstListed(t *testing.T) {
	baseURL, q := newServer(t,
		modelsReply("zeta", "alpha"),
		jsonReply(http.StatusOK, `{"choices":[{"message":{"content":"OK"}}]}`),
	)
	s, _, _ := newTestService(t, nil)
	result := s.TestConnection(context.Background(), ProviderInput{Kind: kindOpenAICompatible, BaseURL: baseURL, APIKey: "sk"})
	if !result.OK || result.Model != "alpha" {
		t.Errorf("result = %+v", result)
	}
	if !strings.Contains(string(q.requests()[1].body), `"model":"alpha"`) {
		t.Errorf("the test did not use the first listed model: %s", q.requests()[1].body)
	}
}

func TestConnectionFailureIsReported(t *testing.T) {
	baseURL, _ := newServer(t, jsonReply(http.StatusUnauthorized, `{"error":{"message":"bad"}}`))
	s, _, _ := newTestService(t, nil)
	result := s.TestConnection(context.Background(), ProviderInput{Kind: kindOpenAICompatible, BaseURL: baseURL, Model: "m", APIKey: "sk"})
	if result.OK || result.Error == "" {
		t.Fatalf("result = %+v", result)
	}
	encoded, _ := json.Marshal(result)
	if string(encoded) != `{"ok":false,"error":"`+result.Error+`"}` {
		t.Errorf("failed result JSON = %s", encoded)
	}
}

func TestPickModelPrefersEverydayModels(t *testing.T) {
	if got, _ := pickModel(kindDeepSeek, []string{"deepseek-chat", "deepseek-flash"}); got != "deepseek-flash" {
		t.Errorf("deepseek pick = %q", got)
	}
	if got, ok := pickModel(kindOpenAICompatible, []string{"b", "a"}); !ok || got != "b" {
		t.Errorf("first listed pick = %q, %v", got, ok)
	}
	if _, ok := pickModel(kindOpenAICompatible, nil); ok {
		t.Error("an empty list gave a model")
	}
}

func TestChatModelOverridesTheProvider(t *testing.T) {
	transport, q := newScripted(
		sseReply(anthropicSSE([]sseBlock{{text: "好"}}, "end_turn")),
		sseReply(anthropicSSE([]sseBlock{{text: "好"}}, "end_turn")),
	)
	s, _, _ := newTestService(t, transport)
	chat := newChat(t, s, ProviderInput{Name: "Claude", Kind: kindAnthropic, Model: "claude-opus-5-5", APIKey: "sk-test"})
	runOnce(t, s, chat, "一", (&recorder{}).emit)

	providerID := mustProviderOf(t, s, chat)
	model := "claude-sonnet-5-5"
	if _, err := s.SetChatModel(chat, &providerID, &model); err != nil {
		t.Fatal(err)
	}
	runOnce(t, s, chat, "二", (&recorder{}).emit)
	if !strings.Contains(string(q.requests()[1].body), `"model":"claude-sonnet-5-5"`) {
		t.Errorf("the chat's model was not used: %s", q.requests()[1].body)
	}
}

func TestEventJSONMatchesTheStreamFormat(t *testing.T) {
	cases := map[string]struct {
		event Event
		want  string
	}{
		"thinking":    {Event{Type: "thinking"}, `{"type":"thinking"}`},
		"text":        {Event{Type: "text", Delta: "你"}, `{"type":"text","delta":"你"}`},
		"tool_call":   {Event{Type: "tool_call", ID: "t1", Name: "list_events", Input: json.RawMessage(`{"a":1}`), NeedsApproval: true}, `{"type":"tool_call","id":"t1","name":"list_events","input":{"a":1},"needsApproval":true}`},
		"tool_result": {Event{Type: "tool_result", ID: "t1", OK: true}, `{"type":"tool_result","id":"t1","ok":true}`},
		"declined":    {Event{Type: "tool_result", ID: "t1", Declined: true}, `{"type":"tool_result","id":"t1","ok":false,"declined":true}`},
		"done":        {Event{Type: "done", Items: []DisplayItem{}}, `{"type":"done","items":[]}`},
		"error":       {Event{Type: "error", Message: "坏了"}, `{"type":"error","message":"坏了"}`},
	}
	for name, c := range cases {
		got, err := json.Marshal(c.event)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: got %s (%v), want %s", name, got, err, c.want)
		}
	}
}

func TestParseApprovalNeedsABoolean(t *testing.T) {
	if approve, err := ParseApproval(map[string]any{"approve": true}); err != nil || !approve {
		t.Errorf("got %v, %v", approve, err)
	}
	if _, err := ParseApproval(map[string]any{"approve": "yes"}); err == nil || err.Error() != "需要 approve 字段" {
		t.Errorf("got %v", err)
	}
}

func TestTimeContextIsInBeijingTime(t *testing.T) {
	now := time.Date(2026, 11, 10, 1, 0, 0, 0, time.UTC)
	want := "当前时间：2026年11月10日 星期二 09:00（北京时间）"
	if got := timeContext(now); got != want {
		t.Errorf("timeContext = %q, want %q", got, want)
	}
}

func TestModelListsReportAMissingKey(t *testing.T) {
	transport, _ := newScripted()
	s, _, _ := newTestService(t, transport)
	id, err := s.CreateProvider(ProviderInput{Name: "A", Kind: kindAnthropic, APIKey: "sk-a"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.secrets.Delete(secretName(id)); err != nil {
		t.Fatal(err)
	}
	lists, err := s.ModelLists(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(lists) != 1 || lists[0].ProviderID != id || lists[0].Error != "找不到这个模型服务的 API key。" {
		t.Errorf("lists = %+v", lists)
	}
}
