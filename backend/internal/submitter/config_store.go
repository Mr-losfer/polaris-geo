package submitter

import (
	"strings"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

// 提交相关 settings 键（敏感项以 AES-256-GCM 加密落库）。
const (
	KeyAutoOnPublish        = "submit.auto_on_publish"
	KeyAutoOnUpdate         = "submit.auto_on_update"
	KeyScheduledRetry       = "submit.scheduled_retry"
	KeyIndexNowKey          = "submit.indexnow_key"
	KeyBaiduToken           = "submit.baidu_token"
	KeyBingAPIKey           = "submit.bing_api_key"
	KeyGoogleServiceAccount = "submit.google_service_account"
	KeySo360Token           = "submit.so360_token"
	KeySo360Endpoint        = "submit.so360_endpoint"
	KeyWebhookEndpoint      = "submit.webhook_endpoint"
	KeyWebhookMethod        = "submit.webhook_method"
	KeyWebhookHeaders       = "submit.webhook_headers"
	KeyWebhookBodyTemplate  = "submit.webhook_body_template"
	KeyWebhookToken         = "submit.webhook_token"
	KeyWebhookBatchMode     = "submit.webhook_batch_mode"
)

// EnabledKey 返回引擎启用开关对应的 settings 键。
func EnabledKey(id string) string { return "submit.engine." + id + "_enabled" }

// EngineEnabled 读取指定引擎的启用状态。
func EngineEnabled(st *store.Store, id string) bool {
	def := false
	for _, it := range catalog {
		if it.ID == id {
			def = it.Default
			break
		}
	}
	return st.BoolSetting(EnabledKey(id), def)
}

// LoadEngineConfigs 从 settings 组装各引擎的运行时配置（解密凭据仅驻留内存）。
func LoadEngineConfigs(st *store.Store) map[string]EngineConfig {
	cfg := EngineConfig{
		SiteURL:              st.StringSetting("site.url", ""),
		IndexNowKey:          st.StringSetting(KeyIndexNowKey, ""),
		BaiduToken:           st.EncryptedSetting(KeyBaiduToken),
		BingAPIKey:           st.EncryptedSetting(KeyBingAPIKey),
		GoogleServiceAccount: st.EncryptedSetting(KeyGoogleServiceAccount),
		So360Token:           st.EncryptedSetting(KeySo360Token),
		So360Endpoint:        st.StringSetting(KeySo360Endpoint, ""),
		WebhookEndpoint:      st.StringSetting(KeyWebhookEndpoint, ""),
		WebhookMethod:        st.StringSetting(KeyWebhookMethod, DefaultWebhookMethod),
		WebhookHeaders:       st.StringSetting(KeyWebhookHeaders, ""),
		WebhookBodyTemplate:  st.StringSetting(KeyWebhookBodyTemplate, ""),
		WebhookToken:         st.EncryptedSetting(KeyWebhookToken),
		WebhookBatchMode:     st.BoolSetting(KeyWebhookBatchMode, true),
	}
	out := make(map[string]EngineConfig, len(catalog))
	for _, it := range catalog {
		out[it.ID] = cfg
	}
	return out
}

func maskCredential(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return "••••"
	}
	return s[:3] + "…" + s[len(s)-4:]
}

// BuildEngineMetas 生成 GET /settings/submissions 所需的完整引擎元数据（凭据仅返回掩码）。
func BuildEngineMetas(st *store.Store) []EngineMeta {
	configs := LoadEngineConfigs(st)
	out := make([]EngineMeta, 0, len(catalog))
	for _, it := range catalog {
		cfg := configs[it.ID]
		m := EngineMeta{
			ID:         it.ID,
			Name:       it.Name,
			Mode:       it.Mode,
			Enabled:    st.BoolSetting(EnabledKey(it.ID), it.Default),
			Configured: IsConfigured(it.ID, cfg),
			Hint:       it.Hint,
		}
		switch it.ID {
		case EngineBaiduAPI:
			m.HasCredential = cfg.BaiduToken != ""
			m.CredentialMask = maskCredential(cfg.BaiduToken)
		case EngineBingAPI:
			m.HasCredential = cfg.BingAPIKey != ""
			m.CredentialMask = maskCredential(cfg.BingAPIKey)
		case EngineGoogleIndexing:
			m.HasCredential = cfg.GoogleServiceAccount != ""
			m.CredentialMask = maskCredential(cfg.GoogleServiceAccount)
		case EngineSo360:
			m.HasCredential = cfg.So360Token != ""
			m.CredentialMask = maskCredential(cfg.So360Token)
			m.Endpoint = cfg.So360Endpoint
		case EngineCustomWebhook:
			m.HasCredential = cfg.WebhookToken != ""
			m.CredentialMask = maskCredential(cfg.WebhookToken)
			m.Endpoint = cfg.WebhookEndpoint
		}
		out = append(out, m)
	}
	return out
}

// ActiveSubmitEngines 返回当前已启用且已配置、可执行服务端提交的引擎 ID 列表。
func ActiveSubmitEngines(st *store.Store) []string {
	configs := LoadEngineConfigs(st)
	out := make([]string, 0, len(ServerSubmitEngines()))
	for _, id := range ServerSubmitEngines() {
		if EngineEnabled(st, id) && IsConfigured(id, configs[id]) {
			out = append(out, id)
		}
	}
	return out
}

// IndexNowKeyLocation 返回供搜索引擎验证域名所有权的公开 key 文件地址。
func IndexNowKeyLocation(st *store.Store) string {
	site := strings.TrimRight(strings.TrimSpace(st.StringSetting("site.url", "")), "/")
	key := strings.TrimSpace(st.StringSetting(KeyIndexNowKey, ""))
	if site == "" || key == "" {
		return ""
	}
	return site + "/" + key + ".txt"
}
