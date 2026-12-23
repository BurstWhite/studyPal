package llm

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/jsonx"
)

// DisplayItem is one row of a conversation as the chat view shows it.
type DisplayItem struct {
	// Type is user, assistant or tool.
	Type string
	// Text is set on user and assistant rows.
	Text string
	// ID, Name and Input are set on tool rows. Input is JSON.
	ID    string
	Name  string
	Input json.RawMessage
	// Result is nil while the call is still waiting or running.
	Result *DisplayResult
}

// DisplayResult is what a tool call returned.
type DisplayResult struct {
	OK      bool   `json:"ok"`
	Content string `json:"content"`
}

// MarshalJSON writes the row in the shape the chat view reads.
func (d DisplayItem) MarshalJSON() ([]byte, error) {
	if d.Type == "tool" {
		return jsonx.Marshal(struct {
			Type   string          `json:"type"`
			ID     string          `json:"id"`
			Name   string          `json:"name"`
			Input  json.RawMessage `json:"input"`
			Result *DisplayResult  `json:"result,omitempty"`
		}{d.Type, d.ID, d.Name, d.Input, d.Result})
	}
	return jsonx.Marshal(struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}{d.Type, d.Text})
}

// toolCall is a tool the model asked to run.
type toolCall struct {
	id    string
	name  string
	input json.RawMessage
	// invalid is the text of arguments that are not JSON at all; input is then
	// null.
	invalid *string
}

// toolResult is what a tool call returned, to send back to the model.
type toolResult struct {
	id      string
	content string
	isError bool
}

// conversation is a chat in one provider's wire format. It holds the messages
// exactly as the provider exchanged them, because that is what gets stored and
// replayed.
type conversation interface {
	// addUser appends the user's message. now is shown to the model as context.
	addUser(text string, now time.Time)
	// step asks the model for one response, streams it through send, adds it to
	// the history and returns the tool calls it made.
	step(ctx context.Context, tools []toolDefinition, send func(Event)) ([]toolCall, error)
	// addToolResults appends the results of one response's tool calls.
	addToolResults(results []toolResult)
	// messages are the stored messages, in order.
	messages() []json.RawMessage
	display() ([]DisplayItem, error)
}

// turnError is a failure the user is told about in words. The turn could not
// be completed, and nothing from it is kept.
type turnError struct{ message string }

func (e *turnError) Error() string { return e.message }

func turnFail(message string) error { return &turnError{message} }

// cancelled is the failure of a turn whose request ended.
func cancelled() error { return turnFail("已取消") }

// openConversation opens a chat against its provider, with its history loaded.
func (s *Service) openConversation(chat Chat) (conversation, error) {
	provider, found, err := providerOrNone(s.conn, chat.ProviderID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, turnFail("这段对话使用的模型服务已被删除，请新建对话。")
	}
	if provider.Kind != chat.Kind {
		return nil, turnFail("这段对话使用的模型服务已改成另一种类型，请新建对话。")
	}
	apiKey, err := s.secrets.Get(secretName(provider.ID))
	if err != nil {
		return nil, err
	}
	if apiKey == "" {
		return nil, turnFail("找不到这个模型服务的 API key，请在设置里重新填写。")
	}
	model := provider.Model
	if chat.Model != nil && *chat.Model != "" {
		model = *chat.Model
	}
	if model == "" {
		return nil, turnFail("这段对话还没有选择模型，请在输入框旁选一个。")
	}
	history, err := loadMessages(s.conn, chat.ID)
	if err != nil {
		return nil, err
	}
	baseURL := provider.BaseURL
	if baseURL == "" {
		baseURL = defaultBaseURL[provider.Kind]
	}

	if provider.Kind == kindAnthropic {
		return &anthropicConversation{
			client:   s.anthropicClient(apiKey, baseURL),
			model:    model,
			official: isOfficialURL(baseURL),
			history:  history,
		}, nil
	}
	conv := &openAIConversation{
		client:  s.client,
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		model:   model,
		history: history,
	}
	if isOpenCode(provider.Kind) {
		// OpenCode routes and caches by a stable per-conversation session id, which
		// the Go plan requires.
		key, err := s.sessionKey(chat.ID)
		if err != nil {
			return nil, err
		}
		conv.headers = map[string]string{"User-Agent": userAgent, "x-opencode-session": sessionHeader(key)}
	}
	return conv, nil
}

// displayMessages turns stored messages into rows for the chat view.
func displayMessages(kind ProviderKind, history []json.RawMessage) ([]DisplayItem, error) {
	if usesAnthropicFormat(kind) {
		return displayAnthropic(history)
	}
	return displayOpenAI(history)
}

// raw encodes v as JSON, for values that cannot fail to encode.
func raw(v any) json.RawMessage { return json.RawMessage(jsonx.String(v)) }

// isOfficialURL reports whether a base URL is Anthropic's own endpoint, which is
// the only one that takes the beta features.
func isOfficialURL(baseURL string) bool {
	if baseURL == "" {
		return true
	}
	u, err := url.Parse(baseURL)
	return err == nil && u.Hostname() == anthropicHost
}
