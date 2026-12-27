// Package config 负责读取环境变量与运行时配置。
package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

// Config 保存服务运行所需的所有配置。
type Config struct {
	Addr          string
	DBPath        string
	Secret        string
	AdminUser     string
	AdminPassword string
	Version       string
	Commit        string
	BuildTime     string
	GithubRepo    string
	LogLevel      string
	TrustProxy    bool
	CORSOrigins   []string
}

// Load 从环境变量读取配置，version/commit/buildTime 为编译期注入值（可被环境变量覆盖）。
func Load(version, commit, buildTime string) Config {
	c := Config{
		Addr:          envOr("POLARIS_ADDR", ":8080"),
		DBPath:        envOr("POLARIS_DB_PATH", "./data/polaris.db"),
		Secret:        strings.TrimSpace(os.Getenv("POLARIS_SECRET")),
		AdminUser:     strings.TrimSpace(os.Getenv("POLARIS_ADMIN_USER")),
		AdminPassword: os.Getenv("POLARIS_ADMIN_PASSWORD"),
		Version:       firstNonEmpty(strings.TrimSpace(os.Getenv("POLARIS_VERSION")), version, "dev"),
		Commit:        firstNonEmpty(strings.TrimSpace(os.Getenv("POLARIS_COMMIT")), commit),
		BuildTime:     firstNonEmpty(strings.TrimSpace(os.Getenv("POLARIS_BUILD_TIME")), buildTime),
		GithubRepo:    envOr("POLARIS_GITHUB_REPO", "Mr-losfer/polaris-geo"),
		LogLevel:      strings.ToLower(envOr("POLARIS_LOG", "info")),
		TrustProxy:    envBool("POLARIS_TRUST_PROXY", true),
	}
	if raw := strings.TrimSpace(os.Getenv("POLARIS_CORS_ORIGINS")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if o := strings.TrimRight(strings.TrimSpace(part), "/"); o != "" {
				c.CORSOrigins = append(c.CORSOrigins, o)
			}
		}
	}
	return c
}

// DefaultSettings 返回 settings 表的默认值集合（仅在缺失时写入）。
func DefaultSettings(githubRepo string) map[string]string {
	if strings.TrimSpace(githubRepo) == "" {
		githubRepo = "Mr-losfer/polaris-geo"
	}
	return map[string]string{
		"site.name":             "Polaris GEO",
		"site.url":              "",
		"site.description":      "",
		"site.brand_name":       "",
		"site.brand_aliases":    "",
		"site.default_cta":      "",
		"site.default_language": "zh-CN",
		"site.default_author":   "",
		"site.default_tone":     "专业、克制、可验证",
		"site.tracking_enabled": "true",
		"site.timezone":         "Asia/Shanghai",
		"site.bing_site_auth":   "",
		"site.verify_meta":      "",

		"ai.base_url":      "https://api.openai.com/v1",
		"ai.api_key":       "",
		"ai.model":         "gpt-4o-mini",
		"ai.temperature":   "0.7",
		"ai.max_tokens":    "16384",
		"ai.system_prompt": "",
		"ai.enabled":       "true",

		"update.repo":       githubRepo,
		"update.token":      "",
		"update.auto_check": "true",
		"update.channel":    "stable",

		// 收录提交（submit.*）：凭据字段为空，敏感项由 store.EncryptedSetting 加密落库。
		"submit.auto_on_publish":                "true",
		"submit.auto_on_update":                 "true",
		"submit.scheduled_retry":                "true",
		"submit.indexnow_key":                   "",
		"submit.engine.indexnow_enabled":        "true",
		"submit.engine.baidu_js_enabled":        "true",
		"submit.engine.baidu_api_enabled":       "false",
		"submit.baidu_token":                    "",
		"submit.engine.bing_api_enabled":        "false",
		"submit.bing_api_key":                   "",
		"submit.engine.google_indexing_enabled": "false",
		"submit.google_service_account":         "",
		"submit.engine.so360_enabled":           "false",
		"submit.so360_token":                    "",
		"submit.so360_endpoint":                 "",
		"submit.engine.custom_webhook_enabled":  "false",
		"submit.webhook_endpoint":               "",
		"submit.webhook_method":                 "POST",
		"submit.webhook_headers":                "",
		"submit.webhook_body_template":          "",
		"submit.webhook_token":                  "",
		"submit.webhook_batch_mode":             "true",
	}
}

// EnsureIndexNowKey 在 submit.indexnow_key 为空时生成 32 位小写十六进制 key 并持久化。
// 该 key 需由本服务公开托管（GET /<key>.txt），因此不以加密方式存储。
func EnsureIndexNowKey(st interface {
	GetSetting(string) (string, bool, error)
	SetSetting(string, string) error
}) (string, error) {
	key, ok, err := st.GetSetting("submit.indexnow_key")
	if err != nil {
		return "", err
	}
	if ok && strings.TrimSpace(key) != "" {
		return strings.TrimSpace(key), nil
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成 IndexNow key 失败: %w", err)
	}
	key = hex.EncodeToString(buf)
	if err := st.SetSetting("submit.indexnow_key", key); err != nil {
		return "", fmt.Errorf("保存 IndexNow key 失败: %w", err)
	}
	return key, nil
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if v == "" {
		return def
	}
	switch v {
	case "false", "0", "no", "off":
		return false
	default:
		return true
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
