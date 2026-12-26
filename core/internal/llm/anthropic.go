package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param"
	"github.com/anthropics/anthropic-sdk-go/v2/shared/constant"
)

const (
	anthropicHost = "api.anthropic.com"
	maxTokens     = 64_000
	fallbackBeta  = "server-side-fallback-2026-07-01"
	// maxAttempts is how many times a response the API streamed in an
	// unreadable shape is requested.
	maxAttempts = 3
)

// fallbackModels can have their safety classifiers decline a request, and
// support re-running it on another model inside the same call.
var fallbackModels = []string{
	"claude-fable-5-2",
	"claude-fable-5-1",
	"claude-opus-5-5",
	"claude-opus-5",
	"claude-sonnet-5-5",
}

// errBadStream is a response whose streamed content cannot be assembled, such as
// a tool input that is not JSON.
var errBadStream = errors.New("malformed streamed response")

// streamError is an error event the API sent inside the stream.
type streamError struct{ message string }

func (e *streamError) Error() string { return e.message }

// anthropicClient is the official SDK, configured explicitly. Without the
// environment defaults it would pick up ANTHROPIC_* variables from whatever
// environment the app was launched in, instead of what the user configured.
func (s *Service) anthropicClient(apiKey, baseURL string) anthropic.Client {
	options := []option.RequestOption{
		option.WithoutEnvironmentDefaults(),
		option.WithAPIKey(apiKey),
		option.WithHTTPClient(s.client),
	}
	if baseURL != "" {
		options = append(options, option.WithBaseURL(baseURL))
	}
	return anthropic.NewClient(options...)
}

// describeAnthropicError is the message for a failed call to the API.
func describeAnthropicError(err error) string {
	var apiErr *anthropic.Error
	if !errors.As(err, &apiErr) {
		return connectionFailed
	}
	// Errors inside a stream carry no status of their own.
	status := "?"
	if apiErr.StatusCode >= 400 {
		status = fmt.Sprint(apiErr.StatusCode)
	}
	switch apiErr.StatusCode {
	case 400:
		return "请求被拒绝：" + apiErr.Message
	case 401:
		return "API key 无效，请在设置里检查。"
	case 403:
		return "这个 API key 没有权限使用该模型。"
	case 404:
		return "找不到这个模型或接口地址，请检查模型名称和 Base URL。"
	case 429:
		return "请求过于频繁或额度已用完，请稍后再试。"
	}
	return fmt.Sprintf("模型服务出错（HTTP %s）：%s", status, apiErr.Message)
}

// anthropicConversation talks to the Messages API.
type anthropicConversation struct {
	client anthropic.Client
	model  string
	// official is true for Anthropic's own endpoint, which accepts the newer
	// request fields. Proxies and compatible gateways may not.
	official bool
	history  []json.RawMessage
}

type textBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolResultBlock struct {
	Type      string `json:"type"`
	ToolUseID string `json:"tool_use_id"`
	Content   string `json:"content"`
	IsError   bool   `json:"is_error"`
}

// anthropicMessage is a message of the Messages API. Content is a list of
// blocks.
type anthropicMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

func (c *anthropicConversation) addUser(text string, now time.Time) {
	c.history = append(c.history, raw(anthropicMessage{Role: "user", Content: []textBlock{
		{Type: "text", Text: timeContext(now)},
		{Type: "text", Text: text},
	}}))
}

func (c *anthropicConversation) addToolResults(results []toolResult) {
	blocks := make([]toolResultBlock, 0, len(results))
	for _, result := range results {
		blocks = append(blocks, toolResultBlock{
			Type:      "tool_result",
			ToolUseID: result.id,
			Content:   result.content,
			IsError:   result.isError,
		})
	}
	c.history = append(c.history, raw(anthropicMessage{Role: "user", Content: blocks}))
}

func (c *anthropicConversation) messages() []json.RawMessage { return c.history }

func (c *anthropicConversation) display() ([]DisplayItem, error) {
	return displayAnthropic(c.history)
}

// step sends the conversation and streams the response. A response whose
// tool input cannot be assembled is requested again, a limited number of times.
func (c *anthropicConversation) step(ctx context.Context, tools []toolDefinition, send func(Event)) ([]toolCall, error) {
	useFallback := c.official && slices.Contains(fallbackModels, c.model)
	var message streamedMessage
	for attempt := 1; ; attempt++ {
		var err error
		message, err = c.stream(ctx, tools, useFallback, send)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return nil, cancelled()
		}
		if errors.Is(err, errBadStream) {
			if attempt < maxAttempts {
				continue
			}
			return nil, turnFail(err.Error())
		}
		var streamErr *streamError
		if errors.As(err, &streamErr) {
			return nil, turnFail(fmt.Sprintf("模型服务出错（HTTP ?）：%s", streamErr.message))
		}
		return nil, turnFail(describeAnthropicError(err))
	}

	if message.stopReason == "refusal" {
		return nil, turnFail("模型出于安全策略拒绝了这次请求，可以换个说法再试。")
	}
	blocks := message.blocks()
	var calls []toolCall
	for _, block := range blocks {
		if block["type"] == "tool_use" {
			calls = append(calls, toolCall{
				id:    str(block, "id"),
				name:  str(block, "name"),
				input: raw(block["input"]),
			})
		}
	}
	// A tool input cut off at the token limit can still look like valid JSON.
	if message.stopReason == "max_tokens" && len(calls) > 0 {
		return nil, turnFail("模型的回复超出了长度上限，工具调用不完整，请重试。")
	}
	if len(blocks) == 0 {
		return nil, turnFail("模型没有返回任何内容。")
	}

	// The whole response is kept, thinking blocks included, exactly as returned.
	c.history = append(c.history, raw(anthropicMessage{Role: "assistant", Content: blocks}))
	return calls, nil
}

// stream sends the conversation and feeds each event of the response to message,
// which is returned once the stream ends.
func (c *anthropicConversation) stream(ctx context.Context, tools []toolDefinition, useFallback bool, send func(Event)) (streamedMessage, error) {
	params := anthropic.BetaMessageNewParams{
		Model:     c.model,
		MaxTokens: maxTokens,
		// The system prompt never changes, so it stays a cacheable prefix.
		System: []anthropic.BetaTextBlockParam{{
			Text:         systemPrompt,
			CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
		}},
		Tools:    c.toolParams(tools),
		Messages: c.messageParams(),
	}
	if useFallback {
		// If the model's safety classifiers decline, the API retries the request
		// on another model within the same call.
		params.Betas = []anthropic.AnthropicBeta{fallbackBeta}
		params.Fallbacks = anthropic.BetaFallbacksParamUnion{OfDefault: constant.ValueOf[constant.Default]()}
	}

	stream := c.client.Beta.Messages.NewStreaming(ctx, params)
	defer stream.Close()
	var message streamedMessage
	for stream.Next() {
		if err := message.apply([]byte(stream.Current().RawJSON()), send); err != nil {
			return streamedMessage{}, err
		}
	}
	if err := stream.Err(); err != nil {
		return streamedMessage{}, err
	}
	return message, nil
}

// messageParams sends the stored messages as they are stored.
func (c *anthropicConversation) messageParams() []anthropic.BetaMessageParam {
	messages := make([]anthropic.BetaMessageParam, 0, len(c.history))
	for _, message := range c.history {
		messages = append(messages, param.Override[anthropic.BetaMessageParam](message))
	}
	return messages
}

// anthropicTool is a tool definition as the Messages API takes it.
type anthropicTool struct {
	Name                string          `json:"name"`
	Description         string          `json:"description"`
	InputSchema         json.RawMessage `json:"input_schema"`
	EagerInputStreaming bool            `json:"eager_input_streaming,omitempty"`
}

func (c *anthropicConversation) toolParams(tools []toolDefinition) []anthropic.BetaToolUnionParam {
	params := make([]anthropic.BetaToolUnionParam, 0, len(tools))
	for _, tool := range tools {
		params = append(params, param.Override[anthropic.BetaToolUnionParam](raw(anthropicTool{
			Name:                tool.Name,
			Description:         tool.Description,
			InputSchema:         tool.InputSchema,
			EagerInputStreaming: c.official,
		})))
	}
	return params
}

// streamedBlock is one content block as it is being streamed. Its fields are
// kept as the API sent them, so blocks of types this code does not know
// survive unchanged.
type streamedBlock struct {
	fields map[string]any
	// partial is the JSON of a tool input that is still arriving.
	partial strings.Builder
}

func (b *streamedBlock) appendText(key, text string) {
	previous, _ := b.fields[key].(string)
	b.fields[key] = previous + text
}

// streamedMessage is a response being assembled from its stream events.
type streamedMessage struct {
	order      []*streamedBlock
	byIndex    map[int]*streamedBlock
	stopReason string
}

// apply folds one raw stream event into the message. Text is sent to send as it
// arrives, and thinking is announced when its block starts.
func (m *streamedMessage) apply(data []byte, send func(Event)) error {
	var event struct {
		Type         string          `json:"type"`
		Index        int             `json:"index"`
		ContentBlock json.RawMessage `json:"content_block"`
		Delta        json.RawMessage `json:"delta"`
		Error        struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &event); err != nil {
		return errBadStream
	}
	switch event.Type {
	case "content_block_start":
		fields, err := decodeObject(event.ContentBlock)
		if err != nil {
			return errBadStream
		}
		block := &streamedBlock{fields: fields}
		if m.byIndex == nil {
			m.byIndex = map[int]*streamedBlock{}
		}
		m.order = append(m.order, block)
		m.byIndex[event.Index] = block
		if fields["type"] == "thinking" {
			send(Event{Type: "thinking"})
		}
	case "content_block_delta":
		var delta struct {
			Type        string          `json:"type"`
			Text        string          `json:"text"`
			PartialJSON string          `json:"partial_json"`
			Thinking    string          `json:"thinking"`
			Signature   string          `json:"signature"`
			Citation    json.RawMessage `json:"citation"`
		}
		if err := json.Unmarshal(event.Delta, &delta); err != nil {
			return errBadStream
		}
		if delta.Type == "text_delta" {
			send(Event{Type: "text", Delta: delta.Text})
		}
		block := m.byIndex[event.Index]
		if block == nil {
			return nil
		}
		switch delta.Type {
		case "text_delta":
			block.appendText("text", delta.Text)
		case "input_json_delta":
			block.partial.WriteString(delta.PartialJSON)
		case "thinking_delta":
			block.appendText("thinking", delta.Thinking)
		case "signature_delta":
			block.fields["signature"] = delta.Signature
		case "citations_delta":
			var citation any
			if err := json.Unmarshal(delta.Citation, &citation); err != nil {
				return errBadStream
			}
			citations, _ := block.fields["citations"].([]any)
			block.fields["citations"] = append(citations, citation)
		}
	case "content_block_stop":
		block := m.byIndex[event.Index]
		if block != nil && block.partial.Len() > 0 {
			input := block.partial.String()
			if !json.Valid([]byte(input)) {
				return errBadStream
			}
			block.fields["input"] = json.RawMessage(input)
		}
	case "message_delta":
		var delta struct {
			StopReason *string `json:"stop_reason"`
		}
		if err := json.Unmarshal(event.Delta, &delta); err != nil {
			return errBadStream
		}
		if delta.StopReason != nil {
			m.stopReason = *delta.StopReason
		}
	case "error":
		return &streamError{message: event.Error.Message}
	}
	return nil
}

// blocks returns the finished content blocks, in order.
func (m *streamedMessage) blocks() []map[string]any {
	blocks := make([]map[string]any, 0, len(m.order))
	for _, block := range m.order {
		blocks = append(blocks, block.fields)
	}
	return blocks
}

// decodeObject reads a JSON object, keeping its numbers exactly as written.
func decodeObject(data []byte) (map[string]any, error) {
	var fields map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errBadStream
	}
	return fields, nil
}

func str(fields map[string]any, key string) string {
	value, _ := fields[key].(string)
	return value
}

// storedBlock is one content block of a stored message, as far as the chat view
// needs it.
type storedBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
}

// anthropicBlocks reads a stored message's content, which may be a plain string.
func anthropicBlocks(content json.RawMessage) ([]storedBlock, error) {
	if len(content) == 0 {
		return nil, nil
	}
	var text string
	if err := json.Unmarshal(content, &text); err == nil {
		return []storedBlock{{Type: "text", Text: text}}, nil
	}
	var blocks []storedBlock
	err := json.Unmarshal(content, &blocks)
	return blocks, err
}

// resultText is the text of a tool result, which may be a plain string or a list
// of blocks.
func resultText(content json.RawMessage) string {
	var text string
	if err := json.Unmarshal(content, &text); err == nil {
		return text
	}
	var blocks []storedBlock
	if json.Unmarshal(content, &blocks) != nil {
		return ""
	}
	var out strings.Builder
	for _, block := range blocks {
		if block.Type == "text" {
			out.WriteString(block.Text)
		}
	}
	return out.String()
}

// displayAnthropic turns stored Anthropic messages into rows for the chat view.
func displayAnthropic(history []json.RawMessage) ([]DisplayItem, error) {
	items := []DisplayItem{}
	tools := map[string]int{}
	for _, stored := range history {
		var message struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		}
		if err := json.Unmarshal(stored, &message); err != nil {
			return nil, err
		}
		blocks, err := anthropicBlocks(message.Content)
		if err != nil {
			return nil, err
		}

		var text strings.Builder
		flush := func() {
			if strings.TrimSpace(text.String()) != "" {
				kind := "assistant"
				if message.Role == "user" {
					kind = "user"
				}
				items = append(items, DisplayItem{Type: kind, Text: text.String()})
			}
			text.Reset()
		}
		for _, block := range blocks {
			switch block.Type {
			case "text":
				// The time context is for the model; the user did not type it.
				if message.Role == "user" && strings.HasPrefix(block.Text, contextPrefix) {
					continue
				}
				text.WriteString(block.Text)
			case "tool_use":
				flush()
				tools[block.ID] = len(items)
				items = append(items, DisplayItem{Type: "tool", ID: block.ID, Name: block.Name, Input: block.Input})
			case "tool_result":
				if i, ok := tools[block.ToolUseID]; ok {
					items[i].Result = &DisplayResult{OK: !block.IsError, Content: resultText(block.Content)}
				}
			}
		}
		flush()
	}
	return items, nil
}

// contextPrefix starts the time context every user message carries.
const contextPrefix = "当前时间："
