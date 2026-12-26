package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"iter"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

// contextSeparator sits between the time context and what the user typed in an
// OpenAI-style user message.
const contextSeparator = "\n\n---\n\n"

// errorPrefix flags a failed tool result, because the protocol has no error
// field.
const errorPrefix = "ERROR: "

// openAIConversation talks to a service that speaks the chat-completions
// protocol: streaming, with function tools.
type openAIConversation struct {
	client  *http.Client
	baseURL string
	apiKey  string
	model   string
	// headers are extra request headers the provider needs.
	headers map[string]string
	history []json.RawMessage
}

// textMessage is a system or user message.
type textMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type wireFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type wireToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function wireFunction `json:"function"`
}

// assistantMessage is a model response as it is stored and sent back.
type assistantMessage struct {
	Role    string  `json:"role"`
	Content *string `json:"content"`
	// ReasoningContent is kept only for providers that return it: some reject
	// later requests unless it is sent back unchanged.
	ReasoningContent string         `json:"reasoning_content,omitempty"`
	ToolCalls        []wireToolCall `json:"tool_calls,omitempty"`
}

type toolMessage struct {
	Role       string `json:"role"`
	ToolCallID string `json:"tool_call_id"`
	Content    string `json:"content"`
}

type wireToolFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type wireTool struct {
	Type     string           `json:"type"`
	Function wireToolFunction `json:"function"`
}

type chatRequest struct {
	Model    string            `json:"model"`
	Stream   bool              `json:"stream"`
	Messages []json.RawMessage `json:"messages"`
	Tools    []wireTool        `json:"tools"`
}

func (c *openAIConversation) addUser(text string, now time.Time) {
	c.history = append(c.history, raw(textMessage{Role: "user", Content: timeContext(now) + contextSeparator + text}))
}

func (c *openAIConversation) addToolResults(results []toolResult) {
	for _, result := range results {
		content := result.content
		if result.isError {
			content = errorPrefix + content
		}
		c.history = append(c.history, raw(toolMessage{Role: "tool", ToolCallID: result.id, Content: content}))
	}
}

func (c *openAIConversation) messages() []json.RawMessage { return c.history }

func (c *openAIConversation) display() ([]DisplayItem, error) {
	return displayOpenAI(c.history)
}

// step sends the conversation and streams the response.
func (c *openAIConversation) step(ctx context.Context, tools []toolDefinition, send func(Event)) ([]toolCall, error) {
	request := chatRequest{
		Model:  c.model,
		Stream: true,
		// The system prompt goes first and is not kept in the history.
		Messages: append([]json.RawMessage{raw(textMessage{Role: "system", Content: systemPrompt})}, c.history...),
		Tools:    make([]wireTool, 0, len(tools)),
	}
	for _, tool := range tools {
		request.Tools = append(request.Tools, wireTool{
			Type:     "function",
			Function: wireToolFunction{Name: tool.Name, Description: tool.Description, Parameters: tool.InputSchema},
		})
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	for key, value := range c.headers {
		req.Header.Set(key, value)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, cancelled()
		}
		return nil, turnFail(connectionFailed)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		body, _ := io.ReadAll(resp.Body)
		return nil, turnFail(describeStatus(resp.StatusCode, body))
	}

	choice, err := readChoice(ctx, resp.Body, send)
	if err != nil {
		return nil, err
	}
	calls := choice.calls()
	if choice.finishReason == "length" && len(calls) > 0 {
		return nil, turnFail("模型的回复超出了长度上限，工具调用不完整，请重试。")
	}
	if choice.finishReason == "content_filter" {
		return nil, turnFail("模型服务的内容过滤拦截了这次回复，可以换个说法再试。")
	}
	text := choice.text.String()
	if text == "" && len(calls) == 0 {
		return nil, turnFail("模型没有返回任何内容。")
	}

	message := assistantMessage{Role: "assistant", ReasoningContent: choice.reasoning.String(), ToolCalls: calls}
	if text != "" {
		message.Content = &text
	}
	c.history = append(c.history, raw(message))

	result := make([]toolCall, 0, len(calls))
	for _, call := range calls {
		args := call.Function.Arguments
		if json.Valid([]byte(args)) {
			result = append(result, toolCall{id: call.ID, name: call.Function.Name, input: json.RawMessage(args)})
		} else {
			result = append(result, toolCall{id: call.ID, name: call.Function.Name, invalid: &args})
		}
	}
	return result, nil
}

// chunk is one `data:` payload of a streamed response.
type chunk struct {
	Error   json.RawMessage `json:"error"`
	Choices []chunkChoice   `json:"choices"`
}

type chunkChoice struct {
	FinishReason string `json:"finish_reason"`
	Delta        struct {
		Content          string `json:"content"`
		ReasoningContent string `json:"reasoning_content"`
		ToolCalls        []struct {
			Index    *int   `json:"index"`
			ID       string `json:"id"`
			Function struct {
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			} `json:"function"`
		} `json:"tool_calls"`
	} `json:"delta"`
}

// partialCall is a tool call whose fragments are still arriving. Fragments are
// keyed by index.
type partialCall struct {
	id        string
	name      string
	arguments strings.Builder
}

// streamedChoice is the one choice of a response, assembled from its chunks.
type streamedChoice struct {
	text         strings.Builder
	reasoning    strings.Builder
	finishReason string
	partial      map[int]*partialCall
}

// readChoice reads a whole streamed response. Text and reasoning progress are
// sent through send as they arrive.
func readChoice(ctx context.Context, body io.Reader, send func(Event)) (*streamedChoice, error) {
	choice := &streamedChoice{partial: map[int]*partialCall{}}
	for data, err := range sseData(body) {
		if err != nil {
			if ctx.Err() != nil {
				return nil, cancelled()
			}
			return nil, turnFail("与模型服务的连接中断了，请重试。")
		}
		if data == "[DONE]" {
			break
		}
		if !json.Valid([]byte(data)) {
			continue // keep-alive comments and the like
		}
		// A field of an unexpected type is left empty; the rest still counts.
		var parsed chunk
		_ = json.Unmarshal([]byte(data), &parsed)
		if truthy(parsed.Error) {
			return nil, turnFail("模型服务出错：" + streamedErrorText(parsed.Error))
		}
		if len(parsed.Choices) > 0 {
			choice.add(parsed.Choices[0], send)
		}
	}
	return choice, nil
}

func (s *streamedChoice) add(choice chunkChoice, send func(Event)) {
	if choice.FinishReason != "" {
		s.finishReason = choice.FinishReason
	}
	delta := choice.Delta
	if delta.ReasoningContent != "" {
		if s.reasoning.Len() == 0 {
			send(Event{Type: "thinking"})
		}
		s.reasoning.WriteString(delta.ReasoningContent)
	}
	if delta.Content != "" {
		s.text.WriteString(delta.Content)
		send(Event{Type: "text", Delta: delta.Content})
	}
	for _, fragment := range delta.ToolCalls {
		index := 0
		if fragment.Index != nil {
			index = *fragment.Index
		}
		if index < 0 {
			continue
		}
		slot := s.partial[index]
		if slot == nil {
			slot = &partialCall{}
			s.partial[index] = slot
		}
		if fragment.ID != "" {
			slot.id = fragment.ID
		}
		slot.name += fragment.Function.Name
		slot.arguments.WriteString(fragment.Function.Arguments)
	}
}

// calls returns the tool calls in index order. A call without an id gets one
// made up from the time and its position.
func (s *streamedChoice) calls() []wireToolCall {
	var calls []wireToolCall
	for _, index := range slices.Sorted(maps.Keys(s.partial)) {
		slot := s.partial[index]
		if slot.name == "" {
			continue
		}
		id := slot.id
		if id == "" {
			id = fmt.Sprintf("call_%d_%d", time.Now().UnixMilli(), len(calls))
		}
		arguments := slot.arguments.String()
		if arguments == "" {
			arguments = "{}"
		}
		calls = append(calls, wireToolCall{ID: id, Type: "function", Function: wireFunction{Name: slot.name, Arguments: arguments}})
	}
	return calls
}

// truthy reports whether a raw JSON value would be true in JavaScript.
func truthy(value json.RawMessage) bool {
	switch string(value) {
	case "", "null", "false", "0", `""`:
		return false
	}
	return true
}

// streamedErrorText is the message of a streamed error. A bare error string carries
// none, and gets the generic text.
func streamedErrorText(value json.RawMessage) string {
	var body struct {
		Message *string `json:"message"`
	}
	if json.Unmarshal(value, &body) == nil && body.Message != nil {
		return *body.Message
	}
	return "未知错误"
}

// sseData yields the payload of each `data:` line of a server-sent event stream.
func sseData(body io.Reader) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		reader := bufio.NewReader(body)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				if err != io.EOF {
					yield("", err)
					return
				}
				// The last line may come without a newline.
				if rest := strings.TrimSpace(line); strings.HasPrefix(rest, "data:") {
					yield(strings.TrimSpace(rest[len("data:"):]), nil)
				}
				return
			}
			line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
			if strings.HasPrefix(line, "data:") && !yield(strings.TrimSpace(line[len("data:"):]), nil) {
				return
			}
		}
	}
}

// displayOpenAI turns stored chat-completions messages into rows for the chat
// view.
func displayOpenAI(history []json.RawMessage) ([]DisplayItem, error) {
	items := []DisplayItem{}
	tools := map[string]int{}
	for _, stored := range history {
		var message struct {
			Role       string         `json:"role"`
			Content    *string        `json:"content"`
			ToolCalls  []wireToolCall `json:"tool_calls"`
			ToolCallID string         `json:"tool_call_id"`
		}
		if err := json.Unmarshal(stored, &message); err != nil {
			return nil, err
		}
		content := ""
		if message.Content != nil {
			content = *message.Content
		}
		switch message.Role {
		case "user":
			text := content
			if cut := strings.Index(content, contextSeparator); cut >= 0 {
				text = content[cut+len(contextSeparator):]
			}
			items = append(items, DisplayItem{Type: "user", Text: text})
		case "assistant":
			if strings.TrimSpace(content) != "" {
				items = append(items, DisplayItem{Type: "assistant", Text: content})
			}
			for _, call := range message.ToolCalls {
				// Shown as the raw text when the arguments are not valid JSON.
				input := json.RawMessage(call.Function.Arguments)
				if !json.Valid(input) {
					input = raw(call.Function.Arguments)
				}
				tools[call.ID] = len(items)
				items = append(items, DisplayItem{Type: "tool", ID: call.ID, Name: call.Function.Name, Input: input})
			}
		default:
			if i, ok := tools[message.ToolCallID]; ok {
				failed := strings.HasPrefix(content, errorPrefix)
				if failed {
					content = content[len(errorPrefix):]
				}
				items[i].Result = &DisplayResult{OK: !failed, Content: content}
			}
		}
	}
	return items, nil
}
