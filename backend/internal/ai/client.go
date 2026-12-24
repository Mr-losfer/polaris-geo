package ai

import (
	"net/http"
	"strings"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

// Settings holds AI provider configuration.
type Settings struct {
	BaseURL      string
	APIKey       string
	Model        string
	Temperature  float64
	MaxTokens    int
	SystemPrompt string
	Enabled      bool
}

// LoadSettings reads AI settings from the store (decrypting api_key).
func LoadSettings(st *store.Store) Settings {
	return Settings{
		BaseURL:      st.StringSetting("ai.base_url", "https://api.openai.com/v1"),
		APIKey:       st.EncryptedSetting("ai.api_key"),
		Model:        st.StringSetting("ai.model", "gpt-4o-mini"),
		Temperature:  st.FloatSetting("ai.temperature", 0.7),
		MaxTokens:    st.IntSetting("ai.max_tokens", 16384),
		SystemPrompt: st.StringSetting("ai.system_prompt", ""),
		Enabled:      st.BoolSetting("ai.enabled", true),
	}
}

// NormalizeBaseURL normalizes a user supplied OpenAI-compatible base URL.
// Examples:
//
//	https://api.xxx.com                 -> https://api.xxx.com/v1
//	https://api.xxx.com/v1/             -> https://api.xxx.com/v1
//	https://api.xxx.com/v1/chat/completions -> https://api.xxx.com/v1
//	https://api.xxx.com/openai/v1       -> https://api.xxx.com/openai/v1
func NormalizeBaseURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = "https://api.openai.com/v1"
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	s = strings.TrimRight(s, "/")
	lower := strings.ToLower(s)
	if strings.HasSuffix(lower, "/chat/completions") {
		s = s[:len(s)-len("/chat/completions")]
		s = strings.TrimRight(s, "/")
	}
	idx := strings.Index(s, "://")
	rest := s[idx+3:]
	slash := strings.Index(rest, "/")
	path := ""
	if slash >= 0 {
		path = rest[slash:]
	}
	if path == "" || path == "/" {
		s = s + "/v1"
	}
	return s
}

// Client is a minimal OpenAI-compatible HTTP client.
type Client struct {
	BaseURL string
	APIKey  string
	HC      *http.Client
}

// NewClient creates a client with a normalized base URL.
func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		BaseURL: NormalizeBaseURL(baseURL),
		APIKey:  strings.TrimSpace(apiKey),
		HC: &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				MaxIdleConns:          16,
				IdleConnTimeout:       60 * time.Second,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: 90 * time.Second,
			},
		},
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HC != nil {
		return c.HC
	}
	return http.DefaultClient
}
