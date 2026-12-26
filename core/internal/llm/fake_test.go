package llm

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/host"
)

// memorySecrets is a keychain kept in memory.
type memorySecrets struct {
	mu     sync.Mutex
	values map[string]string
}

func newSecrets() *memorySecrets { return &memorySecrets{values: map[string]string{}} }

func (m *memorySecrets) Get(name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.values[name], nil
}

func (m *memorySecrets) Set(name, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values[name] = value
	return nil
}

func (m *memorySecrets) Delete(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.values, name)
	return nil
}

var _ host.Secrets = (*memorySecrets)(nil)

// reply is what a fake provider answers one request with.
type reply struct {
	status int
	body   string
	// hold keeps the response open after body, until the request is cancelled.
	hold bool
	// sse marks a streamed body.
	sse bool
}

// recorded is one request a fake provider received.
type recorded struct {
	url    string
	header http.Header
	body   []byte
}

// queue answers requests with replies in order and records them.
type queue struct {
	mu      sync.Mutex
	replies []reply
	seen    []recorded
}

func (q *queue) add(r reply) { q.mu.Lock(); defer q.mu.Unlock(); q.replies = append(q.replies, r) }

func (q *queue) take(req *http.Request, body []byte) (reply, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.seen = append(q.seen, recorded{url: req.URL.String(), header: req.Header.Clone(), body: body})
	if len(q.replies) == 0 {
		return reply{}, false
	}
	next := q.replies[0]
	q.replies = q.replies[1:]
	return next, true
}

func (q *queue) requests() []recorded {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]recorded(nil), q.seen...)
}

// scriptedTransport is an http.RoundTripper that answers from a queue, whatever
// the host. It lets tests use the official Anthropic address.
type scriptedTransport struct{ *queue }

func newScripted(replies ...reply) (scriptedTransport, *queue) {
	q := &queue{replies: replies}
	return scriptedTransport{q}, q
}

func (t scriptedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
	}
	next, ok := t.take(req, body)
	if !ok {
		return nil, fmt.Errorf("no scripted reply left for %s", req.URL)
	}
	header := http.Header{"Content-Type": {"application/json"}}
	if next.sse {
		header.Set("Content-Type", "text/event-stream")
	}
	var stream io.Reader = strings.NewReader(next.body)
	if next.hold {
		stream = io.MultiReader(stream, holdUntilDone{req})
	}
	return &http.Response{
		Status:     fmt.Sprintf("%d", next.status),
		StatusCode: next.status,
		Header:     header,
		Body:       io.NopCloser(stream),
		Request:    req,
	}, nil
}

// holdUntilDone blocks until the request is cancelled.
type holdUntilDone struct{ req *http.Request }

func (h holdUntilDone) Read([]byte) (int, error) {
	<-h.req.Context().Done()
	return 0, h.req.Context().Err()
}

// newServer starts an httptest server that answers from a queue. Its address
// is the base URL of a provider.
func newServer(t *testing.T, replies ...reply) (string, *queue) {
	t.Helper()
	q := &queue{replies: replies}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		next, ok := q.take(req, body)
		if !ok {
			http.Error(w, "no reply left", http.StatusInternalServerError)
			return
		}
		contentType := "application/json"
		if next.sse {
			contentType = "text/event-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(next.status)
		io.WriteString(w, next.body)
		if next.hold {
			w.(http.Flusher).Flush()
			<-req.Context().Done()
		}
	}))
	t.Cleanup(server.Close)
	return server.URL, q
}

// sseReply is a successful streamed reply.
func sseReply(body string) reply { return reply{status: http.StatusOK, body: body, sse: true} }

// jsonReply is a reply with a JSON body.
func jsonReply(status int, body string) reply { return reply{status: status, body: body} }

// newTestService opens an empty database and a service that talks through
// transport. changes counts calls to the changed callback.
func newTestService(t *testing.T, transport http.RoundTripper) (*Service, *sql.DB, *atomic.Int32) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	var changes atomic.Int32
	s := New(conn, newSecrets(), transport, func() { changes.Add(1) })
	return s, conn, &changes
}

// seededDB is a database with a few events and assignments, as the tool tests
// expect.
func seededDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := conn.Exec(`
		INSERT INTO events (source, source_id, title, location, starts_at, ends_at) VALUES
		  ('zdbk', 'c1', '数据结构', '东1-101', '2026-11-10T08:00:00+08:00', '2026-11-10T09:35:00+08:00'),
		  ('manual', NULL, '组会', NULL, '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00');
		INSERT INTO assignments (id, course, title, due_at, status) VALUES
		  (1, '数据结构', '实验三', '2026-11-12T23:59:00+08:00', 'open'),
		  (2, '数据结构', '实验二', '2026-11-05T23:59:00+08:00', 'done');
	`); err != nil {
		t.Fatal(err)
	}
	return conn
}

// anthropicSSE is a streamed Messages API response with the given blocks. A
// block is text, or a tool_use whose input is given as JSON text.
type sseBlock struct {
	text     string
	toolID   string
	toolName string
	toolJSON string
}

func anthropicSSE(blocks []sseBlock, stopReason string) string {
	var out strings.Builder
	event := func(name string, data any) {
		encoded, _ := json.Marshal(data)
		fmt.Fprintf(&out, "event: %s\ndata: %s\n\n", name, encoded)
	}
	event("message_start", map[string]any{"type": "message_start", "message": map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-5",
		"content": []any{}, "stop_reason": nil, "stop_sequence": nil,
		"usage": map[string]any{"input_tokens": 10, "output_tokens": 1},
	}})
	for index, block := range blocks {
		if block.toolID == "" {
			event("content_block_start", map[string]any{"type": "content_block_start", "index": index,
				"content_block": map[string]any{"type": "text", "text": ""}})
			for _, piece := range chunks(block.text, 4) {
				event("content_block_delta", map[string]any{"type": "content_block_delta", "index": index,
					"delta": map[string]any{"type": "text_delta", "text": piece}})
			}
		} else {
			event("content_block_start", map[string]any{"type": "content_block_start", "index": index,
				"content_block": map[string]any{"type": "tool_use", "id": block.toolID, "name": block.toolName, "input": map[string]any{}}})
			event("content_block_delta", map[string]any{"type": "content_block_delta", "index": index,
				"delta": map[string]any{"type": "input_json_delta", "partial_json": block.toolJSON}})
		}
		event("content_block_stop", map[string]any{"type": "content_block_stop", "index": index})
	}
	event("message_delta", map[string]any{"type": "message_delta",
		"delta": map[string]any{"stop_reason": stopReason, "stop_sequence": nil},
		"usage": map[string]any{"output_tokens": 20}})
	event("message_stop", map[string]any{"type": "message_stop"})
	return out.String()
}

// chunks cuts text into pieces of at most n runes.
func chunks(text string, n int) []string {
	runes := []rune(text)
	var pieces []string
	for start := 0; start < len(runes); start += n {
		end := min(start+n, len(runes))
		pieces = append(pieces, string(runes[start:end]))
	}
	return pieces
}

// openAISSE is a streamed chat-completions response: one chunk per delta, then
// the finish reason and [DONE].
func openAISSE(deltas []any, finishReason string) string {
	var out bytes.Buffer
	write := func(chunk any) {
		encoded, _ := json.Marshal(chunk)
		fmt.Fprintf(&out, "data: %s\n\n", encoded)
	}
	for _, delta := range deltas {
		write(map[string]any{"choices": []any{map[string]any{"delta": delta, "finish_reason": nil}}})
	}
	write(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{}, "finish_reason": finishReason}}})
	out.WriteString("data: [DONE]\n\n")
	return out.String()
}

// decode parses a JSON request body into a generic value.
func decode(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatalf("request body is not JSON: %v\n%s", err, data)
	}
	return value
}
