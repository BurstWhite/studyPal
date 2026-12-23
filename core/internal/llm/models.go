package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
)

const (
	requestTimeout = 15 * time.Second
	// testTimeout bounds the test message itself, once the model is known.
	testTimeout = 2 * requestTimeout
	// modelsTTL is how long a fetched model list is trusted before it is
	// fetched again.
	modelsTTL     = 30 * time.Minute
	testPrompt    = "Reply with the single word: OK"
	testMaxTokens = 32
	// connectionFailed is what the user sees when a provider cannot be reached.
	connectionFailed = "无法连接到模型服务，请检查网络和 Base URL。"
)

// notChat matches the ids of models in an OpenAI-style list that cannot chat.
var notChat = regexp.MustCompile(`(?i)embed|tts|whisper|dall-e|moderation|image|audio|realtime|transcribe|davinci|babbage|sora`)

// connection is what is needed to reach a provider, saved or still being typed.
type connection struct {
	kind    ProviderKind
	baseURL string
	apiKey  string
}

// base is the address of an OpenAI-style service, without a trailing slash.
func (c connection) base() string {
	base := c.baseURL
	if base == "" {
		base = defaultBaseURL[c.kind]
	}
	return strings.TrimRight(base, "/")
}

// setHeaders adds what an OpenAI-style service needs to a request.
func (c connection) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	if isOpenCode(c.kind) {
		// OpenCode wants a named client, and the Go plan a session on every call.
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("x-opencode-session", sessionHeader(newUUID()))
	}
}

// FetchModels lists the models a service offers, for a provider form that is
// not saved yet. Failures reaching the service are reported as 502.
func (s *Service) FetchModels(ctx context.Context, kind, baseURL, apiKey string) ([]string, error) {
	c := connection{kind: ProviderKind(kind), baseURL: strings.TrimSpace(baseURL), apiKey: strings.TrimSpace(apiKey)}
	switch {
	case !slices.Contains(providerKinds, c.kind):
		return nil, fault.Bad("请选择服务类型")
	case c.apiKey == "":
		return nil, fault.Bad("请填写 API key")
	case c.kind == kindOpenAICompatible && c.baseURL == "":
		return nil, fault.Bad("OpenAI 兼容服务需要填写 Base URL")
	}
	models, err := s.fetchModels(ctx, c)
	if err != nil {
		return nil, fault.With(http.StatusBadGateway, "%s", err.Error())
	}
	return models, nil
}

// fetchModels asks a service for its model ids. Anthropic's list comes newest
// first and is kept in that order; other lists are sorted.
func (s *Service) fetchModels(ctx context.Context, c connection) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if c.kind == kindAnthropic {
		ids := []string{}
		client := s.anthropicClient(c.apiKey, c.baseURL)
		pages := client.Models.ListAutoPaging(ctx, anthropic.ModelListParams{Limit: anthropic.Int(100)})
		for pages.Next() {
			ids = append(ids, pages.Current().ID)
		}
		if err := pages.Err(); err != nil {
			return nil, errors.New(describeAnthropicError(err))
		}
		return ids, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base()+"/models", nil)
	if err != nil {
		return nil, err
	}
	c.setHeaders(req)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, errors.New(connectionFailed)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, errors.New(describeStatus(resp.StatusCode, body))
	}
	var parsed struct {
		Data []struct {
			ID any `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, errors.New("模型服务返回的模型列表无法识别。")
	}
	ids := []string{}
	for _, entry := range parsed.Data {
		if id, ok := entry.ID.(string); ok && !notChat.MatchString(id) {
			ids = append(ids, id)
		}
	}
	collator := collate.New(language.Und)
	slices.SortStableFunc(ids, collator.CompareString)
	return ids, nil
}

// TestResult is the outcome of a connection test: the reply when the service
// answered, and why not when it did not.
type TestResult struct {
	OK        bool
	Model     string
	Reply     string
	LatencyMs int
	Error     string
}

// MarshalJSON writes the result as the settings page reads it.
func (r TestResult) MarshalJSON() ([]byte, error) {
	if !r.OK {
		return jsonx.Marshal(struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		}{false, r.Error})
	}
	return jsonx.Marshal(struct {
		OK        bool   `json:"ok"`
		Model     string `json:"model"`
		Reply     string `json:"reply"`
		LatencyMs int    `json:"latencyMs"`
	}{true, r.Model, r.Reply, r.LatencyMs})
}

// TestConnection sends a short message through a provider that is being set
// up. The model is the one given, else the first one the service lists.
func (s *Service) TestConnection(ctx context.Context, in ProviderInput) TestResult {
	return s.testConnection(ctx, connection{kind: in.Kind, baseURL: in.BaseURL, apiKey: in.APIKey}, in.Model)
}

// TestProvider is TestConnection for a saved provider.
func (s *Service) TestProvider(ctx context.Context, id int64) (TestResult, error) {
	provider, found, err := getProvider(s.conn, id)
	if err != nil {
		return TestResult{}, err
	}
	if !found {
		return TestResult{}, fault.NotFound("模型服务不存在")
	}
	apiKey, err := s.secrets.Get(secretName(id))
	if err != nil {
		return TestResult{}, err
	}
	if apiKey == "" {
		return TestResult{Error: "找不到这个模型服务的 API key，请删除后重新添加。"}, nil
	}
	return s.testConnection(ctx, connection{kind: provider.Kind, baseURL: provider.BaseURL, apiKey: apiKey}, provider.Model), nil
}

func (s *Service) testConnection(ctx context.Context, c connection, chosen string) TestResult {
	model := chosen
	if model == "" {
		models, err := s.fetchModels(ctx, c)
		if err != nil {
			return TestResult{Error: "无法获取模型列表：" + err.Error()}
		}
		picked, ok := pickModel(c.kind, models)
		if !ok {
			return TestResult{Error: "这个服务没有列出任何可用的模型。"}
		}
		model = picked
	}

	ctx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()
	started := time.Now()
	reply, err := s.sendTestMessage(ctx, c, model)
	if err != nil {
		if ctx.Err() != nil {
			return TestResult{Error: "等待回复超时了。"}
		}
		return TestResult{Error: err.Error()}
	}
	return TestResult{
		OK:        true,
		Model:     model,
		Reply:     firstUnits(strings.TrimSpace(reply), 200),
		LatencyMs: int(math.Round(float64(time.Since(started)) / float64(time.Millisecond))),
	}
}

// sendTestMessage asks the model for the test reply. For OpenAI-style services
// it sends no token limit: reasoning models spend their budget thinking first,
// and some services reject the field outright.
func (s *Service) sendTestMessage(ctx context.Context, c connection, model string) (string, error) {
	if c.kind == kindAnthropic {
		client := s.anthropicClient(c.apiKey, c.baseURL)
		message, err := client.Messages.New(ctx, anthropic.MessageNewParams{
			Model:     model,
			MaxTokens: testMaxTokens,
			Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(testPrompt))},
		})
		if err != nil {
			return "", errors.New(describeAnthropicError(err))
		}
		var reply strings.Builder
		for _, block := range message.Content {
			if block.Type == "text" {
				reply.WriteString(block.Text)
			}
		}
		return reply.String(), nil
	}

	body, err := jsonx.Marshal(struct {
		Model    string        `json:"model"`
		Stream   bool          `json:"stream"`
		Messages []textMessage `json:"messages"`
	}{model, false, []textMessage{{Role: "user", Content: testPrompt}}})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+"/chat/completions", strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	c.setHeaders(req)
	resp, err := s.client.Do(req)
	if err != nil {
		return "", errors.New(connectionFailed)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", errors.New(describeStatus(resp.StatusCode, raw))
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content *string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", errors.New("模型服务的回复无法识别。")
	}
	if len(parsed.Choices) == 0 || parsed.Choices[0].Message.Content == nil {
		return "", nil
	}
	return *parsed.Choices[0].Message.Content, nil
}

// preferredModels are the models a new chat starts on when nothing says
// otherwise, most preferred first. A kind without an entry takes the first
// model its service lists.
var preferredModels = map[ProviderKind][]string{
	kindDeepSeek: {"deepseek-flash", "deepseek-chat"},
}

// pickModel chooses the model a new chat starts on from a service's list.
func pickModel(kind ProviderKind, models []string) (string, bool) {
	for _, model := range preferredModels[kind] {
		if slices.Contains(models, model) {
			return model, true
		}
	}
	if len(models) == 0 {
		return "", false
	}
	return models[0], true
}

// ModelList is the models one provider offers. Error says why the list could
// not be refreshed; Models is then the last good one.
type ModelList struct {
	ProviderID int64    `json:"providerId"`
	Models     []string `json:"models"`
	Error      string   `json:"error,omitempty"`
}

// cachedList is what the assistant knows about one provider's models.
type cachedList struct {
	models    []string
	err       string
	fetchedAt time.Time
	// pending is open while a fetch runs.
	pending chan struct{}
}

// forgetModels drops a provider's list, after its address or key changed.
func (s *Service) forgetModels(id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.models, id)
}

// ModelLists returns every provider's models. A list fetched before is
// returned at once and refreshed in the background once stale; one never
// fetched is waited for, until ctx ends.
func (s *Service) ModelLists(ctx context.Context) ([]ModelList, error) {
	providers, err := s.ListProviders()
	if err != nil {
		return nil, err
	}
	var pending []chan struct{}
	s.mu.Lock()
	for _, p := range providers {
		entry, known := s.models[p.ID]
		switch {
		case !known:
			entry = &cachedList{}
			s.models[p.ID] = entry
			pending = append(pending, s.refreshLocked(p, entry))
		case entry.pending != nil && entry.fetchedAt.IsZero():
			pending = append(pending, entry.pending)
		case time.Since(entry.fetchedAt) > modelsTTL:
			s.refreshLocked(p, entry)
		}
	}
	s.mu.Unlock()
	for _, done := range pending {
		select {
		case <-done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	lists := make([]ModelList, 0, len(providers))
	for _, p := range providers {
		list := ModelList{ProviderID: p.ID, Models: []string{}}
		if entry := s.models[p.ID]; entry != nil {
			if entry.models != nil {
				list.Models = entry.models
			}
			list.Error = entry.err
		}
		lists = append(lists, list)
	}
	return lists, nil
}

// refreshLocked starts fetching a provider's list unless a fetch is already
// running. Callers hold s.mu. The returned channel is closed when it is done.
func (s *Service) refreshLocked(p Provider, entry *cachedList) chan struct{} {
	if entry.pending != nil {
		return entry.pending
	}
	done := make(chan struct{})
	entry.pending = done
	go func() {
		models, err := s.loadModels(p)
		s.mu.Lock()
		if err != nil {
			entry.err = err.Error()
		} else {
			entry.models, entry.err = models, ""
		}
		entry.fetchedAt = time.Now()
		entry.pending = nil
		s.mu.Unlock()
		close(done)
	}()
	return done
}

func (s *Service) loadModels(p Provider) ([]string, error) {
	apiKey, err := s.secrets.Get(secretName(p.ID))
	if err != nil {
		return nil, err
	}
	if apiKey == "" {
		return nil, errors.New("找不到这个模型服务的 API key。")
	}
	return s.fetchModels(context.Background(), connection{kind: p.Kind, baseURL: p.BaseURL, apiKey: apiKey})
}

// WarmModels fetches every provider's model list in the background, e.g. at
// startup.
func (s *Service) WarmModels() {
	go func() {
		if _, err := s.ModelLists(context.Background()); err != nil {
			log.Printf("fetching model lists failed: %v", err)
		}
	}()
}

// defaultChatModel is the model a new chat with this provider starts on: the
// one set on the provider, else one picked from the list the service gave.
func (s *Service) defaultChatModel(ctx context.Context, p Provider) (string, error) {
	if p.Model != "" {
		return p.Model, nil
	}
	lists, err := s.ModelLists(ctx)
	if err != nil {
		return "", err
	}
	var list *ModelList
	for i := range lists {
		if lists[i].ProviderID == p.ID {
			list = &lists[i]
		}
	}
	if list != nil {
		if model, ok := pickModel(p.Kind, list.Models); ok {
			return model, nil
		}
	}
	if list != nil && list.Error != "" {
		return "", fault.Bad("无法获取「%s」的模型列表：%s", p.Name, list.Error)
	}
	return "", fault.Bad("「%s」没有列出任何可用的模型。", p.Name)
}
