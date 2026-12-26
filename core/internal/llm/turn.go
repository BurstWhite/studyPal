package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
)

// maxSteps limits how many rounds of tool calls one turn may make.
const maxSteps = 12

// declinedMessage is what the model is told when the user refuses a write.
const declinedMessage = "用户没有同意这次操作。"

// Event is one message of a running turn, as the browser receives it. Its JSON
// is the stream's wire format, and only the fields of its Type are written.
type Event struct {
	Type          string
	Delta         string          // text
	ID            string          // tool_call, tool_result
	Name          string          // tool_call
	Input         json.RawMessage // tool_call
	NeedsApproval bool            // tool_call
	OK            bool            // tool_result
	Declined      bool            // tool_result
	Items         []DisplayItem   // done
	Message       string          // error
}

// MarshalJSON writes the event in the shape the chat view reads.
func (e Event) MarshalJSON() ([]byte, error) {
	switch e.Type {
	case "text":
		return jsonx.Marshal(struct {
			Type  string `json:"type"`
			Delta string `json:"delta"`
		}{e.Type, e.Delta})
	case "tool_call":
		return jsonx.Marshal(struct {
			Type          string          `json:"type"`
			ID            string          `json:"id"`
			Name          string          `json:"name"`
			Input         json.RawMessage `json:"input"`
			NeedsApproval bool            `json:"needsApproval"`
		}{e.Type, e.ID, e.Name, e.Input, e.NeedsApproval})
	case "tool_result":
		return jsonx.Marshal(struct {
			Type     string `json:"type"`
			ID       string `json:"id"`
			OK       bool   `json:"ok"`
			Declined bool   `json:"declined,omitempty"`
		}{e.Type, e.ID, e.OK, e.Declined})
	case "done":
		return jsonx.Marshal(struct {
			Type  string        `json:"type"`
			Items []DisplayItem `json:"items"`
		}{e.Type, e.Items})
	case "error":
		return jsonx.Marshal(struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		}{e.Type, e.Message})
	}
	return jsonx.Marshal(struct {
		Type string `json:"type"`
	}{e.Type})
}

// approval is a write the model asked for, waiting for the user's answer.
type approval struct {
	callID string
	// answer is buffered, so answering never waits for the turn.
	answer chan bool
}

// StartTurn checks that a message can be sent to a chat, and marks the chat
// busy until the returned function has run. That function runs the turn and
// streams its events to emit. It must be called exactly once: it is what frees
// the chat. Once ctx ends, emit is no longer called, so emit must not block for
// long.
func (s *Service) StartTurn(chatID int64, text string) (func(ctx context.Context, emit func(Event)), error) {
	text = strings.TrimSpace(text)
	_, found, err := getChat(s.conn, chatID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fault.NotFound("对话不存在")
	}
	if text == "" {
		return nil, fault.Bad("消息不能为空")
	}
	if !s.claim(chatID) {
		return nil, fault.Conflict("上一条消息还在处理中")
	}
	return func(ctx context.Context, emit func(Event)) {
		s.runTurn(ctx, chatID, text, emit)
	}, nil
}

// runTurn runs a turn and reports its outcome. The chat is released before the
// closing event, so the browser can send the next message as soon as it sees
// the turn finish.
func (s *Service) runTurn(ctx context.Context, chatID int64, text string, emit func(Event)) {
	send := func(event Event) {
		if ctx.Err() == nil {
			emit(event)
		}
	}
	var (
		changed bool
		items   []DisplayItem
		err     error
	)
	func() {
		defer s.release(chatID)
		changed, items, err = s.turn(ctx, chatID, text, send)
	}()
	// Tools may have changed the schedule even if the turn failed later.
	if changed {
		s.changed()
	}
	if err != nil {
		send(Event{Type: "error", Message: turnMessage(err)})
		return
	}
	send(Event{Type: "done", Items: items})
}

// turnMessage is what the user is told when a turn fails.
func turnMessage(err error) string {
	var failure *turnError
	if errors.As(err, &failure) {
		return failure.message
	}
	log.Printf("chat turn failed: %v", err)
	return "处理这条消息时出错了，请重试。"
}

// turn runs one message through the conversation, stores what it added, and
// returns the rows to show. changed reports whether a tool changed the schedule,
// even when the turn then failed.
func (s *Service) turn(ctx context.Context, chatID int64, text string, send func(Event)) (changed bool, items []DisplayItem, err error) {
	chat, found, err := getChat(s.conn, chatID)
	if err != nil {
		return false, nil, err
	}
	if !found {
		return false, nil, fault.NotFound("对话不存在")
	}
	conv, err := s.openConversation(chat)
	if err != nil {
		return false, nil, err
	}
	before := len(conv.messages())
	conv.addUser(text, time.Now())

	changed, err = s.loop(ctx, conv, send)
	if err != nil {
		return changed, nil, err
	}
	// Only a turn that ran to completion is kept, so the stored history never
	// ends in a tool call without its result.
	if err := s.appendMessages(chatID, conv.messages()[before:], firstUnits(text, titleLength)); err != nil {
		return changed, nil, err
	}
	items, err = conv.display()
	return changed, items, err
}

// loop asks the model until it answers in plain text, running the tools it
// calls. Every call of one response is announced before any runs, and the
// writes among them wait for the user's answer.
func (s *Service) loop(ctx context.Context, conv conversation, send func(Event)) (changed bool, err error) {
	var pending []*approval
	defer func() { s.withdraw(pending) }()

	for step := 0; step < maxSteps; step++ {
		calls, err := conv.step(ctx, tools, send)
		if err != nil {
			return changed, err
		}
		if len(calls) == 0 {
			return changed, nil
		}

		waits := make([]*approval, len(calls))
		for i, call := range calls {
			if needsApproval(call) {
				waits[i] = s.askApproval(call.id)
				pending = append(pending, waits[i])
			}
		}
		for i, call := range calls {
			send(Event{
				Type:          "tool_call",
				ID:            call.id,
				Name:          call.name,
				Input:         call.input,
				NeedsApproval: waits[i] != nil,
			})
		}

		var results []toolResult
		for i, call := range calls {
			if call.invalid != nil {
				// Hand the unparseable text back so the model can correct itself.
				results = append(results, toolResult{
					id:      call.id,
					isError: true,
					content: jsonx.String(map[string]string{"INVALID_JSON": *call.invalid}),
				})
				send(Event{Type: "tool_result", ID: call.id, OK: false})
				continue
			}
			if waits[i] != nil {
				approved := s.await(ctx, waits[i])
				if ctx.Err() != nil {
					return changed, cancelled()
				}
				if !approved {
					results = append(results, toolResult{id: call.id, isError: true, content: declinedMessage})
					send(Event{Type: "tool_result", ID: call.id, OK: false, Declined: true})
					continue
				}
			}
			if ctx.Err() != nil {
				return changed, cancelled()
			}
			run, err := runTool(s.conn, call.name, call.input)
			if err != nil {
				return changed, err
			}
			changed = changed || run.changed
			results = append(results, toolResult{id: call.id, content: run.content, isError: run.isError})
			send(Event{Type: "tool_result", ID: call.id, OK: !run.isError})
		}
		// Every result of one response goes back in a single message.
		conv.addToolResults(results)
	}
	return changed, turnFail("模型连续调用工具的次数过多，已停止")
}

// needsApproval is whether a call is a write, which the user must approve.
// An unparseable call is never run, so there is nothing to approve.
func needsApproval(call toolCall) bool {
	tool, found := findTool(call.name)
	return found && tool.Write && call.invalid == nil
}

// askApproval registers a write as waiting for the user's answer.
func (s *Service) askApproval(callID string) *approval {
	a := &approval{callID: callID, answer: make(chan bool, 1)}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.approvals[callID] = a
	return a
}

// await waits for the user's answer to a write. Without one, when ctx ends, the
// write is declined.
func (s *Service) await(ctx context.Context, a *approval) bool {
	select {
	case approved := <-a.answer:
		return approved
	case <-ctx.Done():
		return false
	}
}

// withdraw forgets approvals that a turn stopped waiting for.
func (s *Service) withdraw(approvals []*approval) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range approvals {
		if s.approvals[a.callID] == a {
			delete(s.approvals, a.callID)
		}
	}
}

// Approve answers a write the assistant is waiting to make. approve false
// declines it.
func (s *Service) Approve(callID string, approve bool) error {
	s.mu.Lock()
	a, found := s.approvals[callID]
	delete(s.approvals, callID)
	s.mu.Unlock()
	if !found {
		return fault.NotFound("这次操作已经不在等待确认")
	}
	a.answer <- approve
	return nil
}

// ParseApproval reads the user's answer from a request body.
func ParseApproval(raw map[string]any) (bool, error) {
	approve, ok := raw["approve"].(bool)
	if !ok {
		return false, fault.Bad("需要 approve 字段")
	}
	return approve, nil
}

// claim marks a chat busy. It reports false when a turn is already running.
func (s *Service) claim(chatID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[chatID] {
		return false
	}
	s.running[chatID] = true
	return true
}

func (s *Service) release(chatID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.running, chatID)
}

func (s *Service) isRunning(chatID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[chatID]
}

// weekdays are the names of the days of the week, from Sunday.
var weekdays = [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}

// timeContext is the line that tells the model when a message was sent.
func timeContext(now time.Time) string {
	local := now.In(clock.Beijing)
	return fmt.Sprintf("当前时间：%d年%d月%d日 %s %02d:%02d（北京时间）",
		local.Year(), int(local.Month()), local.Day(), weekdays[local.Weekday()], local.Hour(), local.Minute())
}
