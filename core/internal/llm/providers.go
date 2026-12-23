package llm

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// ProviderKind is the protocol a provider speaks and where it is reached when
// the user leaves the Base URL blank.
type ProviderKind string

const (
	kindAnthropic        ProviderKind = "anthropic"
	kindOpenAICompatible ProviderKind = "openai-compatible"
	kindDeepSeek         ProviderKind = "deepseek"
	kindOpenCode         ProviderKind = "opencode"
	kindOpenCodeGo       ProviderKind = "opencode-go"
)

var providerKinds = []ProviderKind{
	kindAnthropic, kindOpenAICompatible, kindDeepSeek, kindOpenCode, kindOpenCodeGo,
}

// defaultBaseURL has no entry for the kinds that need the user's Base URL.
// DeepSeek and OpenCode speak the OpenAI chat-completions protocol.
var defaultBaseURL = map[ProviderKind]string{
	kindDeepSeek: "https://api.deepseek.com",
	// OpenCode serves pay-as-you-go and the Go subscription from different
	// addresses. A Go key sent to the pay-as-you-go one is charged against a
	// credit balance the subscriber does not have, and fails with HTTP 402.
	kindOpenCode:   "https://opencode.ai/inference/openai/v1",
	kindOpenCodeGo: "https://opencode.ai/inference/go/openai/v1",
}

// userAgent is how studyPal identifies itself; OpenCode asks clients not to
// use a generic one.
const userAgent = "studyPal/0.1.0"

func isOpenCode(kind ProviderKind) bool {
	return kind == kindOpenCode || kind == kindOpenCodeGo
}

// Provider is a configured model service. Its API key is not part of it: keys
// live in the keychain.
type Provider struct {
	ID   int64        `json:"id"`
	Name string       `json:"name"`
	Kind ProviderKind `json:"kind"`
	// BaseURL is empty for the kind's default endpoint.
	BaseURL string `json:"baseUrl"`
	// Model is what new chats start on; empty means one is picked from the
	// service's own list.
	Model     string `json:"model"`
	IsDefault bool   `json:"isDefault"`
}

// ProviderInput is a provider as the user typed it.
type ProviderInput struct {
	Name    string
	Kind    ProviderKind
	BaseURL string
	Model   string
	// APIKey is required when creating. When updating, empty keeps the
	// stored key.
	APIKey string
}

func secretName(id int64) string { return fmt.Sprintf("provider-%d", id) }

// ParseProviderInput validates a provider from a request body. creating
// requires an API key.
func ParseProviderInput(raw map[string]any, creating bool) (ProviderInput, error) {
	field := func(key string) string {
		value, _ := raw[key].(string)
		return strings.TrimSpace(value)
	}
	kind := ProviderKind(field("kind"))
	if !slices.Contains(providerKinds, kind) {
		return ProviderInput{}, fault.Bad("请选择服务类型")
	}
	baseURL := field("baseUrl")
	if kind == kindOpenAICompatible && baseURL == "" {
		return ProviderInput{}, fault.Bad("OpenAI 兼容服务需要填写 Base URL")
	}
	if baseURL != "" && !isHTTPURL(baseURL) {
		return ProviderInput{}, fault.Bad("Base URL 必须以 http:// 或 https:// 开头")
	}
	// The model is optional: chats pick theirs from the service's list.
	model := field("model")
	apiKey := field("apiKey")
	if creating && apiKey == "" {
		return ProviderInput{}, fault.Bad("请填写 API key")
	}
	name := field("name")
	if name == "" {
		name = model
	}
	if name == "" {
		name = defaultName(kind, baseURL)
	}
	return ProviderInput{Name: name, Kind: kind, BaseURL: baseURL, Model: model, APIKey: apiKey}, nil
}

func isHTTPURL(text string) bool {
	u, err := url.Parse(text)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// defaultName is what a provider is called when the user gives it no name.
func defaultName(kind ProviderKind, baseURL string) string {
	switch kind {
	case kindAnthropic:
		return "Anthropic"
	case kindDeepSeek:
		return "DeepSeek"
	case kindOpenCode:
		return "OpenCode"
	case kindOpenCodeGo:
		return "OpenCode Go"
	}
	if u, err := url.Parse(baseURL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return "OpenAI 兼容服务"
}

func scanProvider(scan func(...any) error) (p Provider, err error) {
	var kind string
	var isDefault int
	err = scan(&p.ID, &p.Name, &kind, &p.BaseURL, &p.Model, &isDefault)
	p.Kind = ProviderKind(kind)
	p.IsDefault = isDefault == 1
	return p, err
}

const providerColumns = "id, name, kind, base_url, model, is_default"

// ListProviders returns every provider, oldest first.
func (s *Service) ListProviders() ([]Provider, error) {
	return db.All(s.conn, scanProvider, "SELECT "+providerColumns+" FROM providers ORDER BY id")
}

func getProvider(q db.Q, id int64) (Provider, bool, error) {
	return db.One(q, scanProvider, "SELECT "+providerColumns+" FROM providers WHERE id = ?", id)
}

// CreateProvider stores a provider and its key. The first provider becomes the
// default.
func (s *Service) CreateProvider(in ProviderInput) (id int64, err error) {
	err = db.Tx(s.conn, func(tx db.Q) error {
		count, err := db.Count(tx, "SELECT count(*) FROM providers")
		if err != nil {
			return err
		}
		isDefault := 0
		if count == 0 {
			isDefault = 1
		}
		id, err = db.Insert(tx, `INSERT INTO providers (name, kind, base_url, model, is_default)
			VALUES (?, ?, ?, ?, ?)`, in.Name, string(in.Kind), in.BaseURL, in.Model, isDefault)
		if err != nil {
			return err
		}
		// A provider without its key is useless, so the row goes with a failed write.
		return s.secrets.Set(secretName(id), in.APIKey)
	})
	return id, err
}

// UpdateProvider replaces a provider's settings. An empty API key keeps the
// stored one. Its cached model list is dropped.
func (s *Service) UpdateProvider(id int64, in ProviderInput) error {
	err := db.Tx(s.conn, func(tx db.Q) error {
		changed, err := db.Exec(tx, `UPDATE providers SET name = ?, kind = ?, base_url = ?, model = ?
			WHERE id = ?`, in.Name, string(in.Kind), in.BaseURL, in.Model, id)
		if err != nil {
			return err
		}
		if changed == 0 {
			return fault.NotFound("模型服务不存在")
		}
		if in.APIKey == "" {
			return nil
		}
		return s.secrets.Set(secretName(id), in.APIKey)
	})
	s.forgetModels(id)
	return err
}

// DeleteProvider removes a provider and its key. Chats that used it keep their
// history but can no longer continue. One provider always stays the default.
func (s *Service) DeleteProvider(id int64) error {
	err := db.Tx(s.conn, func(tx db.Q) error {
		provider, found, err := getProvider(tx, id)
		if err != nil {
			return err
		}
		if !found {
			return fault.NotFound("模型服务不存在")
		}
		if _, err := db.Exec(tx, "DELETE FROM providers WHERE id = ?", id); err != nil {
			return err
		}
		if provider.IsDefault {
			_, err = db.Exec(tx, "UPDATE providers SET is_default = 1 WHERE id = (SELECT min(id) FROM providers)")
		}
		return err
	})
	if err != nil {
		return err
	}
	s.forgetModels(id)
	return s.secrets.Delete(secretName(id))
}

// SetDefaultProvider makes one provider the default.
func (s *Service) SetDefaultProvider(id int64) error {
	return db.Tx(s.conn, func(tx db.Q) error {
		_, found, err := getProvider(tx, id)
		if err != nil {
			return err
		}
		if !found {
			return fault.NotFound("模型服务不存在")
		}
		if _, err := db.Exec(tx, "UPDATE providers SET is_default = 0"); err != nil {
			return err
		}
		_, err = db.Exec(tx, "UPDATE providers SET is_default = 1 WHERE id = ?", id)
		return err
	})
}

// describeStatus is the message for a failed HTTP request to a provider.
func describeStatus(status int, body []byte) string {
	detail := firstUnits(string(body), 300)
	var parsed struct {
		Error any `json:"error"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil {
		switch e := parsed.Error.(type) {
		case string:
			if e != "" {
				detail = e
			}
		case map[string]any:
			if message, ok := e["message"].(string); ok && message != "" {
				detail = message
			}
		}
	}
	switch status {
	case http.StatusUnauthorized:
		return "API key 无效，请在设置里检查。"
	case http.StatusForbidden:
		return "这个 API key 没有权限：" + detail
	case http.StatusNotFound:
		return "找不到这个模型或接口地址，请检查模型名称和 Base URL。"
	case http.StatusTooManyRequests:
		return "请求过于频繁或额度已用完，请稍后再试。"
	}
	return fmt.Sprintf("模型服务返回 HTTP %d：%s", status, detail)
}
