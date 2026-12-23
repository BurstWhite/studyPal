package llm

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// Chat is a conversation as the sidebar lists it. A chat keeps the wire format
// of the provider it started with, because its stored messages are replayed to
// that provider exactly as they were exchanged.
type Chat struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	// ProviderID is nil once the provider has been removed.
	ProviderID *int64       `json:"providerId"`
	Kind       ProviderKind `json:"kind"`
	// Model is nil when the chat uses its provider's default model.
	Model     *string `json:"model"`
	UpdatedAt string  `json:"updatedAt"`
}

// ChatDetail is a conversation with its messages as the chat view shows them.
type ChatDetail struct {
	Chat  Chat          `json:"chat"`
	Items []DisplayItem `json:"items"`
}

const chatColumns = "id, title, provider_id, kind, model, updated_at"

// titleLength is how much of the first message names a chat.
const titleLength = 30

func scanChat(scan func(...any) error) (c Chat, err error) {
	var kind string
	err = scan(&c.ID, &c.Title, &c.ProviderID, &kind, &c.Model, &c.UpdatedAt)
	c.Kind = ProviderKind(kind)
	return c, err
}

func getChat(q db.Q, id int64) (Chat, bool, error) {
	return db.One(q, scanChat, "SELECT "+chatColumns+" FROM chats WHERE id = ?", id)
}

// ListChats returns every conversation, most recently used first.
func (s *Service) ListChats() ([]Chat, error) {
	return db.All(s.conn, scanChat, "SELECT "+chatColumns+" FROM chats ORDER BY updated_at DESC, id DESC")
}

// GetChat returns a conversation with its messages.
func (s *Service) GetChat(id int64) (ChatDetail, error) {
	chat, found, err := getChat(s.conn, id)
	if err != nil {
		return ChatDetail{}, err
	}
	if !found {
		return ChatDetail{}, fault.NotFound("对话不存在")
	}
	history, err := loadMessages(s.conn, id)
	if err != nil {
		return ChatDetail{}, err
	}
	items, err := displayMessages(chat.Kind, history)
	if err != nil {
		return ChatDetail{}, err
	}
	return ChatDetail{Chat: chat, Items: items}, nil
}

// ParseChatChoice reads the provider and model a request names for a chat. A
// provider id that is not a whole number, and a blank model, count as not
// given.
func ParseChatChoice(raw map[string]any) (providerID *int64, model *string) {
	if n, ok := raw["providerId"].(float64); ok && n == math.Trunc(n) {
		id := int64(n)
		providerID = &id
	}
	if text, ok := raw["model"].(string); ok {
		if text = strings.TrimSpace(text); text != "" {
			model = &text
		}
	}
	return providerID, model
}

// CreateChat starts a conversation with a provider. Without a model, the chat
// starts on the one the provider or its service picks, and records it.
func (s *Service) CreateChat(ctx context.Context, providerID *int64, model *string) (Chat, error) {
	provider, found, err := providerOrNone(s.conn, providerID)
	if err != nil {
		return Chat{}, err
	}
	if !found {
		return Chat{}, fault.Bad("请先选择一个模型服务")
	}
	chosen := ""
	if model != nil {
		chosen = strings.TrimSpace(*model)
	}
	if chosen == "" {
		if chosen, err = s.defaultChatModel(ctx, provider); err != nil {
			return Chat{}, err
		}
	}
	id, err := db.Insert(s.conn, "INSERT INTO chats (provider_id, kind, model, session_key) VALUES (?, ?, ?, ?)",
		provider.ID, string(provider.Kind), chosen, newUUID())
	if err != nil {
		return Chat{}, err
	}
	chat, _, err := getChat(s.conn, id)
	return chat, err
}

// providerOrNone looks up an optional provider id; the result is not found when
// the id is nil or unknown.
func providerOrNone(q db.Q, id *int64) (Provider, bool, error) {
	if id == nil {
		return Provider{}, false, nil
	}
	return getProvider(q, *id)
}

// SetChatModel points a conversation at another provider or model from now
// on. Its history stays, so only a provider with the same wire format can take
// it over.
func (s *Service) SetChatModel(id int64, providerID *int64, model *string) (Chat, error) {
	if s.isRunning(id) {
		return Chat{}, fault.Conflict("上一条消息还在处理中")
	}
	provider, found, err := providerOrNone(s.conn, providerID)
	if err != nil {
		return Chat{}, err
	}
	if !found {
		return Chat{}, fault.NotFound("模型服务不存在")
	}
	err = db.Tx(s.conn, func(tx db.Q) error {
		chat, found, err := getChat(tx, id)
		if err != nil {
			return err
		}
		if !found {
			return fault.NotFound("对话不存在")
		}
		if usesAnthropicFormat(provider.Kind) != usesAnthropicFormat(chat.Kind) {
			n, err := db.Count(tx, "SELECT count(*) FROM messages WHERE chat_id = ?", id)
			if err != nil {
				return err
			}
			if n > 0 {
				return fault.Conflict("这个模型使用另一种消息格式，需要重置上下文后才能切换。")
			}
		}
		_, err = db.Exec(tx, "UPDATE chats SET provider_id = ?, kind = ?, model = ? WHERE id = ?",
			provider.ID, string(provider.Kind), optionalText(model), id)
		return err
	})
	if err != nil {
		return Chat{}, err
	}
	chat, _, err := getChat(s.conn, id)
	return chat, err
}

// DeleteChat removes a conversation and its messages.
func (s *Service) DeleteChat(id int64) error {
	changed, err := db.Exec(s.conn, "DELETE FROM chats WHERE id = ?", id)
	if err != nil {
		return err
	}
	if changed == 0 {
		return fault.NotFound("对话不存在")
	}
	return nil
}

func usesAnthropicFormat(kind ProviderKind) bool { return kind == kindAnthropic }

// optionalText is the SQL value of a text that may be absent.
func optionalText(text *string) any {
	if text == nil || *text == "" {
		return nil
	}
	return *text
}

// loadMessages returns a conversation's stored messages, each exactly as it was
// stored.
func loadMessages(q db.Q, chatID int64) ([]json.RawMessage, error) {
	return db.All(q, func(scan func(...any) error) (json.RawMessage, error) {
		var content string
		err := scan(&content)
		return json.RawMessage(content), err
	}, "SELECT content FROM messages WHERE chat_id = ? ORDER BY id", chatID)
}

// appendMessages stores the messages a finished turn added, and names an
// untitled chat after its first message.
func (s *Service) appendMessages(chatID int64, messages []json.RawMessage, titleIfEmpty string) error {
	return db.Tx(s.conn, func(tx db.Q) error {
		for _, message := range messages {
			var head struct {
				Role string `json:"role"`
			}
			if err := json.Unmarshal(message, &head); err != nil {
				return err
			}
			if _, err := db.Exec(tx, "INSERT INTO messages (chat_id, role, content) VALUES (?, ?, ?)",
				chatID, head.Role, string(message)); err != nil {
				return err
			}
		}
		_, err := db.Exec(tx, `UPDATE chats SET updated_at = datetime('now'),
			title = CASE WHEN title = '' THEN ? ELSE title END WHERE id = ?`, titleIfEmpty, chatID)
		return err
	})
}

// sessionKey returns a conversation's session key, making one for chats that
// predate them.
func (s *Service) sessionKey(chatID int64) (string, error) {
	key, _, err := db.One(s.conn, func(scan func(...any) error) (string, error) {
		var stored sql.NullString
		err := scan(&stored)
		return stored.String, err
	}, "SELECT session_key FROM chats WHERE id = ?", chatID)
	if err != nil || key != "" {
		return key, err
	}
	key = newUUID()
	_, err = db.Exec(s.conn, "UPDATE chats SET session_key = ? WHERE id = ?", key, chatID)
	return key, err
}

// sessionHeader is the x-opencode-session value for a session key: "ses_"
// followed by the key without its dashes.
func sessionHeader(key string) string {
	return "ses_" + strings.ReplaceAll(key, "-", "")
}

// newUUID returns a random version 4 UUID, written as crypto.randomUUID does.
func newUUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
