package llm

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/BurstWhite/studyPal/core/internal/fault"
)

func TestParseProviderInputValidates(t *testing.T) {
	cases := map[string]struct {
		raw      map[string]any
		creating bool
		message  string
	}{
		"no kind":          {map[string]any{}, true, "请选择服务类型"},
		"openai needs url": {map[string]any{"kind": "openai-compatible", "apiKey": "k"}, true, "OpenAI 兼容服务需要填写 Base URL"},
		"bad url":          {map[string]any{"kind": "openai-compatible", "baseUrl": "ftp://x", "apiKey": "k"}, true, "Base URL 必须以 http:// 或 https:// 开头"},
		"key needed":       {map[string]any{"kind": "anthropic"}, true, "请填写 API key"},
	}
	for name, c := range cases {
		_, err := ParseProviderInput(c.raw, c.creating)
		var f *fault.Error
		if !errors.As(err, &f) || f.Message != c.message {
			t.Errorf("%s: got %v, want %q", name, err, c.message)
		}
	}
	in, err := ParseProviderInput(map[string]any{"kind": "anthropic", "apiKey": " k ", "model": "claude-opus-5-5"}, true)
	if err != nil || in.Name != "claude-opus-5-5" || in.APIKey != "k" {
		t.Errorf("got %+v, %v", in, err)
	}
	if _, err := ParseProviderInput(map[string]any{"kind": "anthropic"}, false); err != nil {
		t.Errorf("an update may omit the key: %v", err)
	}
}

func TestKeysGoToTheKeyStoreAndOneProviderIsDefault(t *testing.T) {
	s, _, _ := newTestService(t, nil)
	first, err := s.CreateProvider(ProviderInput{Name: "A", Kind: kindAnthropic, APIKey: "sk-a"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.CreateProvider(ProviderInput{Name: "B", Kind: kindAnthropic, APIKey: "sk-b"})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.secrets.Get(secretName(first)); got != "sk-a" {
		t.Errorf("key for %d = %q", first, got)
	}
	list, err := s.ListProviders()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || !list[0].IsDefault || list[1].IsDefault {
		t.Fatalf("providers = %+v", list)
	}
	if err := s.SetDefaultProvider(second); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProvider(second); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListProviders()
	if len(list) != 1 || list[0].ID != first || !list[0].IsDefault {
		t.Errorf("after deleting the default, providers = %+v", list)
	}
	if got, _ := s.secrets.Get(secretName(second)); got != "" {
		t.Error("the key of a deleted provider was kept")
	}
}

func TestUpdateKeepsTheStoredKeyWhenNoneIsGiven(t *testing.T) {
	s, _, _ := newTestService(t, nil)
	id, err := s.CreateProvider(ProviderInput{Name: "A", Kind: kindAnthropic, APIKey: "sk-a"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateProvider(id, ProviderInput{Name: "A2", Kind: kindAnthropic, Model: "claude-opus-5-5"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.secrets.Get(secretName(id)); got != "sk-a" {
		t.Errorf("key = %q, want the stored key", got)
	}
	if err := s.UpdateProvider(999, ProviderInput{Name: "x", Kind: kindAnthropic}); err == nil {
		t.Error("updating a missing provider succeeded")
	}
}

// TestEnvironmentCredentialsAreIgnored proves the Anthropic client never reads
// credentials or the base URL from the environment.
func TestEnvironmentCredentialsAreIgnored(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "env-key")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "env-token")
	t.Setenv("ANTHROPIC_BASE_URL", "https://env.example.invalid")

	transport, q := newScripted(sseReply(anthropicSSE([]sseBlock{{text: "好"}}, "end_turn")))
	s, _, _ := newTestService(t, transport)
	chat := newChat(t, s, ProviderInput{Name: "Claude", Kind: kindAnthropic, Model: "claude-opus-5-5", APIKey: "sk-stored"})
	runOnce(t, s, chat, "你好", (&recorder{}).emit)

	request := q.requests()[0]
	if !strings.HasPrefix(request.url, "https://api.anthropic.com/") {
		t.Errorf("request went to %s, not the official address", request.url)
	}
	// The SDK's WithAPIKey carries the key as a bearer token.
	if got := request.header.Get("Authorization"); got != "Bearer sk-stored" {
		t.Errorf("Authorization = %q, want the stored key only", got)
	}
	if request.header.Get("X-Api-Key") != "" {
		t.Error("an environment or unexpected key header was sent")
	}
}

func TestOfficialAnthropicGetsFallbacksAndEagerStreaming(t *testing.T) {
	transport, q := newScripted(sseReply(anthropicSSE([]sseBlock{{text: "好"}}, "end_turn")))
	s, _, _ := newTestService(t, transport)
	chat := newChat(t, s, ProviderInput{Name: "Claude", Kind: kindAnthropic, Model: "claude-opus-5-5", APIKey: "sk-test"})
	runOnce(t, s, chat, "你好", (&recorder{}).emit)

	request := q.requests()[0]
	if got := request.header.Get("anthropic-beta"); got != "server-side-fallback-2026-07-01" {
		t.Errorf("anthropic-beta = %q", got)
	}
	body := decode(t, request.body)
	if body["fallbacks"] != "default" {
		t.Errorf("fallbacks = %v", body["fallbacks"])
	}
	for _, tool := range body["tools"].([]any) {
		if tool.(map[string]any)["eager_input_streaming"] != true {
			t.Fatalf("tool %v lacks eager_input_streaming", tool)
		}
	}
}

func TestChatChoiceParsing(t *testing.T) {
	providerID, model := ParseChatChoice(map[string]any{"providerId": float64(3), "model": "  "})
	if providerID == nil || *providerID != 3 || model != nil {
		t.Errorf("got %v, %v", providerID, model)
	}
	providerID, model = ParseChatChoice(map[string]any{"providerId": 1.5, "model": " m "})
	if providerID != nil || model == nil || *model != "m" {
		t.Errorf("got %v, %v", providerID, model)
	}
}

func TestChatStoresFinishedTurnsAndCanChangeModel(t *testing.T) {
	transport, _ := newScripted(sseReply(anthropicSSE([]sseBlock{{text: "好"}}, "end_turn")))
	s, _, _ := newTestService(t, transport)
	chat := newChat(t, s, ProviderInput{Name: "Claude", Kind: kindAnthropic, Model: "claude-opus-5-5", APIKey: "sk-test"})
	runOnce(t, s, chat, "你好", (&recorder{}).emit)

	detail, err := s.GetChat(chat)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Chat.Title != "你好" || len(detail.Items) != 2 {
		t.Fatalf("chat = %+v", detail)
	}

	model := "claude-sonnet-5-5"
	providerID := mustProviderOf(t, s, chat)
	updated, err := s.SetChatModel(chat, &providerID, &model)
	if err != nil {
		t.Fatalf("a model change within one format should work: %v", err)
	}
	if updated.Model == nil || *updated.Model != model {
		t.Errorf("model = %v", updated.Model)
	}

	other, err := s.CreateProvider(ProviderInput{Name: "DeepSeek", Kind: kindDeepSeek, Model: "deepseek-chat", APIKey: "sk-d"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetChatModel(chat, &other, nil); err == nil {
		t.Error("a chat with stored messages must not switch wire format")
	}
}

// mustProviderOf finds the provider a chat uses.
func mustProviderOf(t *testing.T, s *Service, chat int64) int64 {
	t.Helper()
	c, _, err := getChat(s.conn, chat)
	if err != nil || c.ProviderID == nil {
		t.Fatalf("chat %d has no provider: %v", chat, err)
	}
	return *c.ProviderID
}

func TestChatNeedsAUsableProvider(t *testing.T) {
	s, _, _ := newTestService(t, nil)
	if _, err := s.CreateChat(context.Background(), nil, nil); err == nil {
		t.Fatal("a chat without a provider was created")
	}
	chat := newChat(t, s, ProviderInput{Name: "B", Kind: kindAnthropic, APIKey: "sk-b", Model: "claude-opus-5-5"})
	if err := s.DeleteProvider(mustProviderOf(t, s, chat)); err != nil {
		t.Fatal(err)
	}
	var rec recorder
	runOnce(t, s, chat, "你好", rec.emit)
	events := rec.list()
	if len(events) != 1 || events[0].Type != "error" || events[0].Message != "这段对话使用的模型服务已被删除，请新建对话。" {
		t.Errorf("events = %+v", events)
	}
}

func TestDeepSeekKeepsHeadersOff(t *testing.T) {
	baseURL, q := newServer(t, sseReply(openAISSE([]any{map[string]any{"content": "好"}}, "stop")))
	s, _, _ := newTestService(t, nil)
	chat := newChat(t, s, ProviderInput{Name: "D", Kind: kindDeepSeek, BaseURL: baseURL, Model: "deepseek-chat", APIKey: "sk-d"})
	runOnce(t, s, chat, "你好", (&recorder{}).emit)
	if got := q.requests()[0].header.Get("x-opencode-session"); got != "" {
		t.Errorf("DeepSeek got an OpenCode session header: %q", got)
	}
}

func TestOpenCodeSessionIsStablePerChat(t *testing.T) {
	baseURL, q := newServer(t,
		sseReply(openAISSE([]any{map[string]any{"content": "一"}}, "stop")),
		sseReply(openAISSE([]any{map[string]any{"content": "二"}}, "stop")),
	)
	s, _, _ := newTestService(t, nil)
	chat := newChat(t, s, ProviderInput{Name: "OC", Kind: kindOpenCode, BaseURL: baseURL, Model: "m", APIKey: "sk-o"})
	runOnce(t, s, chat, "第一句", (&recorder{}).emit)
	runOnce(t, s, chat, "第二句", (&recorder{}).emit)

	requests := q.requests()
	first := requests[0].header.Get("x-opencode-session")
	if !strings.HasPrefix(first, "ses_") || strings.Contains(first, "-") || len(first) != len("ses_")+32 {
		t.Errorf("session = %q", first)
	}
	if requests[1].header.Get("x-opencode-session") != first {
		t.Error("the session changed between turns of one chat")
	}
	if requests[0].header.Get("User-Agent") != "studyPal/0.1.0" {
		t.Errorf("User-Agent = %q", requests[0].header.Get("User-Agent"))
	}
	if requests[0].header.Get("Authorization") != "Bearer sk-o" {
		t.Error("OpenCode request lacks the bearer key")
	}
}
