package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"
)

// Provider supplies editable defaults, never credentials.
type Provider struct {
	Name, Keys, Models string
	Model              Model
}

var Providers = []Provider{
	{"DeepSeek", "https://platform.deepseek.com/api_keys", "https://api.deepseek.com/models", Model{Endpoint: "https://api.deepseek.com/chat/completions", Format: FormatChatCompletions, Model: "deepseek-flash", Auth: AuthBearer}},
	{"OpenAI", "https://platform.openai.com/api-keys", "https://api.openai.com/v1/models", Model{Endpoint: "https://api.openai.com/v1/responses", Format: FormatResponses, Model: "gpt-5-mini", Auth: AuthBearer}},
	{"Anthropic", "https://platform.claude.com/settings/keys", "https://api.anthropic.com/v1/models", Model{Endpoint: "https://api.anthropic.com/v1/messages", Format: FormatAnthropicMessages, Auth: AuthXAPIKey}},
	{"OpenRouter", "https://openrouter.ai/settings/keys", "https://openrouter.ai/api/v1/models", Model{Endpoint: "https://openrouter.ai/api/v1/chat/completions", Format: FormatChatCompletions, Auth: AuthBearer}},
	{"自定义 OpenAI 兼容服务", "", "", Model{Format: FormatChatCompletions, Auth: AuthBearer}},
}

// Endpoint accepts a base URL or an exact request URL. Pasted paths and
// query strings survive normalization, including compatible gateway prefixes.
func Endpoint(raw string, f Format, base bool) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || !base || u.Host == "" {
		return raw
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	for _, end := range []string{"/chat/completions", "/responses", "/messages"} {
		if strings.HasSuffix(path, end) {
			return raw
		}
	}
	if path == "" {
		path = "/v1"
	}
	switch f {
	case FormatResponses:
		path += "/responses"
	case FormatAnthropicMessages:
		path += "/messages"
	default:
		path += "/chat/completions"
	}
	u.RawPath = path
	u.Path, _ = url.PathUnescape(path)
	return u.String()
}

// Original returns an immutable version token for an optimistic edit.
func (s *Store) Original() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return bytes.Clone(s.raw)
}

var ErrChanged = errors.New("配置已被修改，请重新打开设置后再试")

// Replace serializes the compare-and-replace with other in-process edits.
// Never hold the disk lock while notifying the UI.
func (s *Store) Replace(before, after []byte) error {
	s.reload.Lock()
	data, err := os.ReadFile(s.path)
	if err == nil && !bytes.Equal(data, before) {
		err = ErrChanged
	}
	if err == nil && !bytes.Equal(data, after) {
		err = WriteFile(s.path, after)
	}
	s.reload.Unlock()
	s.Reload()
	return err
}

// WithModel validates just the edit the form owns, before any network I/O.
func (s *Store) WithModel(original []byte, m Model, replaceLegacy bool) ([]byte, *Model, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(original, &root); err != nil || root == nil {
		return nil, nil, errors.New("请先修复 config.json 的语法")
	}
	if (root["models"] != nil || root["defaultModel"] != nil) && !replaceLegacy {
		return nil, nil, ErrLegacy
	}
	delete(root, "models")
	delete(root, "defaultModel")
	m.APIKey = strings.TrimSpace(m.APIKey)
	m.Model = strings.TrimSpace(m.Model)
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, nil, err
	}
	root["model"] = raw
	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	c, err := Decode(data)
	if err != nil {
		return nil, nil, err
	}
	if s.check != nil {
		if err := s.check(c); err != nil {
			return nil, nil, err
		}
	}
	if c.Model.Auth != AuthNone && c.Model.APIKey == "" {
		return nil, nil, errors.New("请填写 API Key，或在连接详情中选择无需认证")
	}
	return append(data, '\n'), c.Model, nil
}

var ErrLegacy = errors.New("旧版多模型配置将被替换，请保管好原密钥，再点一次确认")
