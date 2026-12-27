// Package submitter 实现向各大第三方搜索引擎/收录服务的 URL 通知提交。
// 注意：所有提交仅通知引擎来抓取，不保证收录、排名或展示效果。
package submitter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// EngineIndexNow IndexNow（Bing / Yandex / Naver / Seznam / Yep 等成员）。
	EngineIndexNow = "indexnow"
	// EngineBaiduJS 百度自动推送 JS：页面端行为，后端不执行服务端提交。
	EngineBaiduJS = "baidu_js"
	// EngineBaiduAPI 百度普通收录 API。
	EngineBaiduAPI = "baidu_api"
	// EngineBingAPI Bing URL Submission API。
	EngineBingAPI = "bing_api"
	// EngineGoogleIndexing Google Indexing API。
	EngineGoogleIndexing = "google_indexing"
	// EngineSo360 360 搜索主动推送。
	EngineSo360 = "so360"
	// EngineCustomWebhook 自定义 Webhook。
	EngineCustomWebhook = "custom_webhook"

	ModeZeroConfig = "zero_config"
	ModeAPIKey     = "api_key"

	DefaultIndexNowEndpoint = "https://api.indexnow.org/indexnow"
	DefaultBaiduEndpoint    = "http://data.zz.baidu.com/urls"
	DefaultBingEndpoint     = "https://ssl.bing.com/webmaster/api.svc/json/SubmitUrlBatch"
	DefaultGoogleTokenURI   = "https://oauth2.googleapis.com/token"
	DefaultGooglePublishURL = "https://indexing.googleapis.com/v3/urlNotifications:publish"
	GoogleIndexingScope     = "https://www.googleapis.com/auth/indexing"
	DefaultSo360Endpoint    = "https://data.360.cn/api/submit"
	BaiduJSScript           = "https://zz.bdstatic.com/linksubmit/push.js"
	DefaultWebhookMethod    = "POST"

	maxErrorBodyRunes   = 300
	maxResponseRunes    = 1000
	defaultHTTPTimeout  = 15 * time.Second
	maxIndexNowURLs     = 10000
	maxBaiduURLs        = 2000
	maxBingURLs         = 500
	maxSo360URLs        = 2000
	maxWebhookBatchURLs = 100
)

// Engine 是单个可服务端提交引擎的统一接口。
type Engine interface {
	ID() string
	Submit(ctx context.Context, cfg EngineConfig, urls []string) (Result, error)
}

// EngineConfig 保存执行一次提交所需的全部配置（凭据由调用方从加密设置解密后填充）。
type EngineConfig struct {
	SiteURL string // 站点首页地址，如 https://example.com

	IndexNowKey      string
	IndexNowEndpoint string // 可覆盖（测试或私有实例），默认 https://api.indexnow.org/indexnow

	BaiduToken    string
	BaiduEndpoint string // 可覆盖，默认 http://data.zz.baidu.com/urls（官方为 HTTP）

	BingAPIKey   string
	BingEndpoint string // 可覆盖，默认 https://ssl.bing.com/webmaster/api.svc/json/SubmitUrlBatch

	GoogleServiceAccount string // Google Service Account JSON 原文（加密存储）
	GoogleTokenURI       string // 可覆盖，默认 https://oauth2.googleapis.com/token
	GooglePublishURL     string // 可覆盖，默认 https://indexing.googleapis.com/v3/urlNotifications:publish

	So360Token    string
	So360Endpoint string // 可覆盖，默认 https://data.360.cn/api/submit

	WebhookEndpoint     string
	WebhookMethod       string
	WebhookHeaders      string // JSON 对象字符串
	WebhookBodyTemplate string
	WebhookToken        string
	WebhookBatchMode    bool

	HTTPClient *http.Client // 为空时使用 15 秒超时的默认客户端
}

// Result 是一次提交的归一化结果；Message 与 ResponseJSON 已脱敏，可安全持久化与返回。
type Result struct {
	HTTPStatus     int               `json:"http_status"`
	SubmittedCount int               `json:"submitted_count"`
	Message        string            `json:"message"`
	ResponseJSON   string            `json:"response_json"`
	Rejected       map[string]string `json:"-"` // 可选：批次内被上游明确拒绝的 URL 与原因
}

// EngineMeta 是返回给后台的引擎元数据。
type EngineMeta struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Mode           string `json:"mode"`
	Enabled        bool   `json:"enabled"`
	Configured     bool   `json:"configured"`
	HasCredential  bool   `json:"has_credential"`
	CredentialMask string `json:"credential_mask"`
	Endpoint       string `json:"endpoint"`
	Hint           string `json:"hint"`
}

type catalogItem struct {
	ID      string
	Name    string
	Mode    string
	Default bool
	Hint    string
}

var catalog = []catalogItem{
	{
		ID: EngineIndexNow, Name: "IndexNow（Bing / Yandex / Naver 等）", Mode: ModeZeroConfig, Default: true,
		Hint: "免配置，系统自动生成 32 位 key 并由本站公开托管 /indexnow.txt（同时兼容 /<key>.txt）；一次提交通知 IndexNow 成员引擎抓取，不保证收录。",
	},
	{
		ID: EngineBaiduJS, Name: "百度自动推送 JS（页面端）", Mode: ModeZeroConfig, Default: true,
		Hint: "免配置，公开文章页注入百度官方 push.js，由百度蜘蛛访问时自动推送；属于页面端行为，后端不统计提交成功次数。",
	},
	{
		ID: EngineBaiduAPI, Name: "百度普通收录 API", Mode: ModeAPIKey,
		Hint: "在百度搜索资源平台获取 token；text/plain 每行一个 URL，单批最多 2000 条，仅通知抓取。百度官方接口为 HTTP，不接受 HTTPS 证书校验的二级域名。",
	},
	{
		ID: EngineBingAPI, Name: "Bing URL Submission API", Mode: ModeAPIKey,
		Hint: "在 Bing Webmaster Tools 获取 API Key；JSON 批量提交，单批最多 500 条，注意配额限制。",
	},
	{
		ID: EngineGoogleIndexing, Name: "Google Indexing API", Mode: ModeAPIKey,
		Hint: "填写 Google Service Account JSON（含 private_key、client_email）。Google 官方限制：Indexing API 主要面向 JobPosting / BroadcastEvent 等限时内容，普通网页建议同时使用 sitemap.xml 与 Search Console。",
	},
	{
		ID: EngineSo360, Name: "360 搜索主动推送", Mode: ModeAPIKey,
		Hint: "填写 360 站长平台 token；接口以 360 站长平台当前说明为准，可按需自定义 endpoint。",
	},
	{
		ID: EngineCustomWebhook, Name: "自定义 Webhook（搜狗/神马/自建）", Mode: ModeAPIKey,
		Hint: "适配搜狗、神马或自建分发服务；body_template 支持 {{urls}}（JSON 数组）、{{url}}（仅单条）、{{site_url}}、{{token}}。",
	},
}

// Catalog 返回全部引擎元数据定义（含页面端 baidu_js）。
func Catalog() []EngineMeta {
	out := make([]EngineMeta, 0, len(catalog))
	for _, it := range catalog {
		out = append(out, EngineMeta{
			ID: it.ID, Name: it.Name, Mode: it.Mode, Enabled: it.Default, Hint: it.Hint,
		})
	}
	return out
}

// KnownEngine 判断引擎 ID 是否在契约清单内。
func KnownEngine(id string) bool {
	for _, it := range catalog {
		if it.ID == id {
			return true
		}
	}
	return false
}

// ServerSubmitEngines 返回参与服务端提交的引擎 ID（不含页面端 baidu_js）。
func ServerSubmitEngines() []string {
	out := make([]string, 0, len(catalog))
	for _, it := range catalog {
		if it.ID != EngineBaiduJS {
			out = append(out, it.ID)
		}
	}
	return out
}

// SupportsServerSubmit 判断引擎是否支持服务端提交。
func SupportsServerSubmit(id string) bool {
	return KnownEngine(id) && id != EngineBaiduJS
}

// BatchLimit 返回单个引擎一次上游请求允许的最大 URL 数。
func BatchLimit(id string, batchMode bool) int {
	switch id {
	case EngineIndexNow:
		return maxIndexNowURLs
	case EngineBaiduAPI, EngineSo360:
		return maxBaiduURLs
	case EngineBingAPI:
		return maxBingURLs
	case EngineGoogleIndexing:
		return 1
	case EngineCustomWebhook:
		if batchMode {
			return maxWebhookBatchURLs
		}
		return 1
	default:
		return 0
	}
}

// IsConfigured 判断引擎是否具备提交所需的凭据或公开 key。
func IsConfigured(id string, cfg EngineConfig) bool {
	switch id {
	case EngineIndexNow:
		return strings.TrimSpace(cfg.IndexNowKey) != ""
	case EngineBaiduJS:
		return true
	case EngineBaiduAPI:
		return strings.TrimSpace(cfg.BaiduToken) != ""
	case EngineBingAPI:
		return strings.TrimSpace(cfg.BingAPIKey) != ""
	case EngineGoogleIndexing:
		sa := strings.TrimSpace(cfg.GoogleServiceAccount)
		if sa == "" {
			return false
		}
		var probe struct {
			ClientEmail string `json:"client_email"`
			PrivateKey  string `json:"private_key"`
		}
		return json.Unmarshal([]byte(sa), &probe) == nil &&
			strings.TrimSpace(probe.ClientEmail) != "" && strings.TrimSpace(probe.PrivateKey) != ""
	case EngineSo360:
		return strings.TrimSpace(cfg.So360Token) != ""
	case EngineCustomWebhook:
		ep := strings.TrimSpace(cfg.WebhookEndpoint)
		return (strings.HasPrefix(ep, "https://") || strings.HasPrefix(ep, "http://")) &&
			strings.TrimSpace(urlHost(ep)) != ""
	default:
		return false
	}
}

// Submit 将一批 URL 提交给指定引擎。
func Submit(ctx context.Context, engineID string, cfg EngineConfig, urls []string) (Result, error) {
	eng := Get(engineID)
	if eng == nil {
		return Result{}, fmt.Errorf("不支持的提交引擎：%s", engineID)
	}
	if len(urls) == 0 {
		return Result{}, fmt.Errorf("提交 URL 列表不能为空")
	}
	return eng.Submit(ctx, cfg, urls)
}

// Get 返回对应引擎实现；baidu_js 为页面端行为，返回 nil。
func Get(id string) Engine {
	switch id {
	case EngineIndexNow:
		return indexNowEngine{}
	case EngineBaiduAPI:
		return baiduAPIEngine{}
	case EngineBingAPI:
		return bingAPIEngine{}
	case EngineGoogleIndexing:
		return googleIndexingEngine{}
	case EngineSo360:
		return so360Engine{}
	case EngineCustomWebhook:
		return customWebhookEngine{}
	default:
		return nil
	}
}

// ShouldSkipByDedup 依据去重策略判断是否本次提交应跳过：
// 同一 (url, engine) 若存在 created_at >= articleUpdatedAt 的 success 记录则跳过；force=true 忽略去重。
func ShouldSkipByDedup(
	force bool, articleUpdatedAt int64,
	hasRecent func(url, engine string, since int64) (bool, error),
	url, engine string,
) (bool, error) {
	if force || articleUpdatedAt <= 0 || hasRecent == nil {
		return false, nil
	}
	ok, err := hasRecent(url, engine, articleUpdatedAt)
	if err != nil {
		return false, err
	}
	return ok, nil
}

func (c EngineConfig) client() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: defaultHTTPTimeout}
}

// secrets 返回所有需要脱敏的凭据片段（含 URL 编码形态，避免错误里的查询参数泄露）。
func (c EngineConfig) secrets() []string {
	raw := []string{
		c.BaiduToken, c.BingAPIKey, c.GoogleServiceAccount,
		c.So360Token, c.WebhookToken, c.IndexNowKey,
	}
	out := make([]string, 0, len(raw)*2)
	for _, s := range raw {
		if s == "" {
			continue
		}
		out = append(out, s)
		if esc := url.QueryEscape(s); esc != s {
			out = append(out, esc)
		}
	}
	return out
}

// sanitizeText 将文本中的凭据替换为占位符并按 rune 截断，避免日志/消息泄露密钥。
func sanitizeText(s string, cfg EngineConfig, maxRunes int) string {
	for _, secret := range cfg.secrets() {
		if len(secret) < 4 {
			continue
		}
		s = strings.ReplaceAll(s, secret, "[REDACTED]")
	}
	// 额外覆盖 Service Account JSON 中的私钥与 access_token 片段。
	var sa struct {
		PrivateKey string `json:"private_key"`
	}
	if json.Unmarshal([]byte(cfg.GoogleServiceAccount), &sa) == nil && len(sa.PrivateKey) >= 8 {
		s = strings.ReplaceAll(s, sa.PrivateKey, "[REDACTED]")
	}
	if maxRunes > 0 && utf8.RuneCountInString(s) > maxRunes {
		runes := []rune(s)
		s = string(runes[:maxRunes]) + "…"
	}
	return strings.TrimSpace(s)
}

func readBody(rc io.ReadCloser) string {
	if rc == nil {
		return ""
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, 4096))
	if err != nil {
		return ""
	}
	return string(b)
}

// sanitizedError 构造不含凭据的错误信息，同时保留截断后的上游响应摘要。
func sanitizedError(cfg EngineConfig, status int, body string, fallback string) (string, string) {
	cleanBody := sanitizeText(body, cfg, maxErrorBodyRunes)
	respJSON := sanitizeText(body, cfg, maxResponseRunes)
	msg := fallback
	if cleanBody != "" {
		msg = fmt.Sprintf("%s（HTTP %d）：%s", fallback, status, cleanBody)
	}
	return msg, respJSON
}

func validHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && strings.TrimSpace(u.Hostname()) != ""
}

func urlHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func siteHost(siteURL string) string {
	return strings.TrimSpace(urlHost(siteURL))
}

func baseSiteURL(siteURL string) string {
	return strings.TrimRight(strings.TrimSpace(siteURL), "/")
}
