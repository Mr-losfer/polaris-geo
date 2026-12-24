// Package tracker handles referer/UA/UTM classification and IP hashing.
package tracker

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/url"
	"strings"
)

// Info is the classification result.
type Info struct {
	Source string // direct|search|social|ai|external
	Engine string
	Device string // desktop|mobile|tablet|bot|other
	Bot    bool
}

type engineRule struct {
	suffix string
	engine string
}

var aiHosts = []engineRule{
	{"chatgpt.com", "ChatGPT"},
	{"chat.openai.com", "ChatGPT"},
	{"perplexity.ai", "Perplexity"},
	{"gemini.google.com", "Gemini"},
	{"bard.google.com", "Gemini"},
	{"claude.ai", "Claude"},
	{"copilot.microsoft.com", "Copilot"},
	{"doubao.com", "\u8c46\u5305"},
	{"kimi.moonshot.cn", "Kimi"},
	{"kimi.com", "Kimi"},
	{"chat.deepseek.com", "DeepSeek"},
	{"deepseek.com", "DeepSeek"},
	{"yuanbao.tencent.com", "\u817e\u8baf\u5143\u5b9d"},
	{"yiyan.baidu.com", "\u6587\u5fc3\u4e00\u8a00"},
	{"tongyi.aliyun.com", "\u901a\u4e49\u5343\u95ee"},
	{"metaso.cn", "\u79d8\u5854"},
	{"grok.com", "Grok"},
	{"x.ai", "Grok"},
}

var searchHosts = []engineRule{
	{"bing.com", "Bing"},
	{"baidu.com", "\u767e\u5ea6"},
	{"so.com", "360"},
	{"sogou.com", "\u641c\u72d7"},
	{"duckduckgo.com", "DuckDuckGo"},
	{"naver.com", "Naver"},
	{"ecosia.org", "Ecosia"},
	{"yandex.ru", "Yandex"},
	{"yandex.com", "Yandex"},
	{"yandex.net", "Yandex"},
}

var socialHosts = []string{
	"weibo.com", "weibo.cn", "weixin.qq.com", "mp.weixin.qq.com", "wechat.com",
	"weixin.com", "zhihu.com", "xiaohongshu.com", "douyin.com", "tiktok.com",
	"twitter.com", "x.com", "t.co", "facebook.com", "fb.com", "linkedin.com",
	"reddit.com", "youtube.com", "youtu.be", "bilibili.com", "b23.tv",
}

var botTokens = []string{
	"bot/", "bot ", "bot;", "bot)", "bot-", " bot", "robot",
	"spider", "crawler", "crawl", "headless", "slurp", "mediapartners",
	"facebookexternalhit", "phantomjs", "puppeteer", "playwright", "selenium",
	"curl/", "wget/", "go-http-client", "python-requests", "okhttp", "scrapy",
	"archiver", "gptbot", "claudebot", "perplexitybot", "bytespider",
	"petalbot", "semrushbot", "ahrefsbot",
}

// classifyHost maps a hostname (already lowercased, no port) to source/engine.
func classifyHost(host, path string) (source, engine string) {
	if host == "" {
		return "direct", ""
	}
	host = strings.TrimSuffix(host, ".")
	if strings.HasPrefix(host, "www.") {
		host = strings.TrimPrefix(host, "www.")
	}
	// bing.com/chat is Copilot, other bing.com paths are search.
	if (host == "bing.com" || strings.HasSuffix(host, ".bing.com")) &&
		(path == "/chat" || strings.HasPrefix(path, "/chat/") || strings.HasPrefix(path, "/chat?")) {
		return "ai", "Copilot"
	}
	// AI engines first.
	for _, r := range aiHosts {
		if host == r.suffix || strings.HasSuffix(host, "."+r.suffix) {
			return "ai", r.engine
		}
	}
	// Google is matched broadly: google.com, google.co.jp, www.google.com.hk ...
	if isGoogleHost(host) {
		return "search", "Google"
	}
	for _, r := range searchHosts {
		if host == r.suffix || strings.HasSuffix(host, "."+r.suffix) {
			return "search", r.engine
		}
	}
	for _, suffix := range socialHosts {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return "social", ""
		}
	}
	if strings.Contains(host, "weixin") || strings.Contains(host, "wechat") {
		return "social", ""
	}
	return "external", host
}

func isGoogleHost(host string) bool {
	if host == "google.com" || strings.HasPrefix(host, "google.") {
		return true
	}
	if strings.HasPrefix(host, "www.google.") {
		return true
	}
	return strings.Contains(host, ".google.")
}

// IsBotUA reports whether the user agent looks like a bot/crawler.
func IsBotUA(ua string) bool {
	if strings.TrimSpace(ua) == "" {
		return false
	}
	lower := strings.ToLower(ua)
	lower = strings.ReplaceAll(lower, "cubot", "")
	for _, tok := range botTokens {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	return strings.HasSuffix(lower, "bot")
}

func detectDevice(ua string) string {
	if strings.TrimSpace(ua) == "" {
		return "other"
	}
	lower := strings.ToLower(ua)
	if strings.Contains(lower, "ipad") || strings.Contains(lower, "tablet") ||
		(strings.Contains(lower, "android") && !strings.Contains(lower, "mobile")) {
		return "tablet"
	}
	switch {
	case strings.Contains(lower, "mobile"), strings.Contains(lower, "iphone"),
		strings.Contains(lower, "ipod"), strings.Contains(lower, "android"),
		strings.Contains(lower, "windows phone"), strings.Contains(lower, "harmonyos"):
		return "mobile"
	default:
		return "desktop"
	}
}

// hostFromURL extracts lowercase hostname (without port) from a URL string.
func hostFromURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		// Try with scheme prefix.
		if !strings.Contains(raw, "://") {
			u2, err2 := url.Parse("http://" + raw)
			if err2 == nil && u2.Host != "" {
				u = u2
			} else {
				return ""
			}
		} else {
			return ""
		}
	}
	return normalizeHost(u.Hostname())
}

func pathFromURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		if !strings.Contains(raw, "://") {
			u2, err2 := url.Parse("http://" + raw)
			if err2 == nil && u2.Host != "" {
				u = u2
			} else {
				return ""
			}
		} else {
			return ""
		}
	}
	if u.Path == "" {
		return "/"
	}
	return u.Path
}

func normalizeHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.TrimSuffix(host, ".")
}

// Classify derives source, engine, device and bot flag.
// Rule order: referer host -> utm_source -> direct.
func Classify(referer, ua, utmSource, siteHost string) Info {
	info := Info{Source: "direct", Device: "desktop"}
	if IsBotUA(ua) {
		info.Bot = true
		info.Device = "bot"
	} else {
		info.Device = detectDevice(ua)
	}

	site := normalizeHost(siteHost)
	if strings.HasPrefix(site, "www.") {
		site = strings.TrimPrefix(site, "www.")
	}

	host := hostFromURL(referer)
	if host != "" {
		// strip www for comparisons
		cmpHost := strings.TrimPrefix(host, "www.")
		if site != "" && cmpHost == site {
			// same-site referer counts as direct
			return info
		}
		source, engine := classifyHost(host, pathFromURL(referer))
		info.Source = source
		info.Engine = engine
		return info
	}

	// No referer: fall back to utm_source.
	utm := strings.TrimSpace(utmSource)
	if utm != "" {
		if strings.Contains(utm, ".") || strings.Contains(utm, "://") || strings.Contains(utm, "/") {
			if h := hostFromURL(utm); h != "" {
				source, engine := classifyHost(h, pathFromURL(utm))
				info.Source = source
				info.Engine = engine
				return info
			}
		}
		// Alias matching for common utm_source values.
		token := strings.ToLower(strings.TrimSpace(utm))
		token = strings.TrimPrefix(token, "www.")
		if source, engine, ok := classifyAlias(token); ok {
			info.Source = source
			info.Engine = engine
			return info
		}
		// Unknown UTM source is treated as external with its value as engine.
		info.Source = "external"
		info.Engine = token
		return info
	}
	return info
}

type aliasRule struct {
	name   string
	source string
	engine string
}

var utmAliases = []aliasRule{
	{"chatgpt", "ai", "ChatGPT"}, {"openai", "ai", "ChatGPT"},
	{"perplexity", "ai", "Perplexity"}, {"gemini", "ai", "Gemini"},
	{"claude", "ai", "Claude"}, {"copilot", "ai", "Copilot"},
	{"doubao", "ai", "\u8c46\u5305"}, {"kimi", "ai", "Kimi"},
	{"deepseek", "ai", "DeepSeek"}, {"yuanbao", "ai", "\u817e\u8baf\u5143\u5b9d"},
	{"yiyan", "ai", "\u6587\u5fc3\u4e00\u8a00"}, {"tongyi", "ai", "\u901a\u4e49\u5343\u95ee"},
	{"metaso", "ai", "\u79d8\u5854"}, {"grok", "ai", "Grok"},
	{"google", "search", "Google"}, {"baidu", "search", "\u767e\u5ea6"},
	{"bing", "search", "Bing"}, {"sogou", "search", "\u641c\u72d7"},
	{"so", "search", "360"}, {"360", "search", "360"},
	{"yandex", "search", "Yandex"}, {"duckduckgo", "search", "DuckDuckGo"},
	{"naver", "search", "Naver"}, {"ecosia", "search", "Ecosia"},
	{"weibo", "social", ""}, {"weixin", "social", ""}, {"wechat", "social", ""},
	{"zhihu", "social", ""}, {"xiaohongshu", "social", ""}, {"douyin", "social", ""},
	{"tiktok", "social", ""}, {"twitter", "social", ""}, {"x", "social", ""},
	{"facebook", "social", ""}, {"linkedin", "social", ""}, {"reddit", "social", ""},
	{"youtube", "social", ""}, {"bilibili", "social", ""},
}

func classifyAlias(token string) (source, engine string, ok bool) {
	// Exact match first, then prefix match for values like "chatgpt.com".
	for _, r := range utmAliases {
		if token == r.name {
			return r.source, r.engine, true
		}
	}
	for _, r := range utmAliases {
		if strings.HasPrefix(token, r.name+".") || strings.HasPrefix(token, r.name+"_") || strings.HasPrefix(token, r.name+"-") {
			return r.source, r.engine, true
		}
	}
	if isGoogleHost(token) {
		return "search", "Google", true
	}
	for _, r := range aiHosts {
		if token == r.suffix || strings.HasSuffix(token, "."+r.suffix) {
			return "ai", r.engine, true
		}
	}
	for _, r := range searchHosts {
		if token == r.suffix || strings.HasSuffix(token, "."+r.suffix) {
			return "search", r.engine, true
		}
	}
	for _, suffix := range socialHosts {
		if token == suffix || strings.HasSuffix(token, "."+suffix) {
			return "social", "", true
		}
	}
	return "", "", false
}

// HashIP returns the first 16 hex chars of sha256(ip + "|" + salt).
func HashIP(ip, salt string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(ip) + "|" + salt))
	return hex.EncodeToString(sum[:])[:16]
}

// ExtractIP gets the client IP from request headers (if trusted) or RemoteAddr.
func ExtractIP(remoteAddr string, headers map[string]string, trustProxy bool) string {
	if trustProxy {
		if xff := strings.TrimSpace(headers["X-Forwarded-For"]); xff != "" {
			first := strings.TrimSpace(strings.Split(xff, ",")[0])
			if ip := normalizeIP(first); ip != "" {
				return ip
			}
		}
		if xr := normalizeIP(headers["X-Real-IP"]); xr != "" {
			return xr
		}
	}
	if ip := normalizeIP(remoteAddr); ip != "" {
		return ip
	}
	return remoteAddr
}

func normalizeIP(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(raw); err == nil {
		raw = h
	}
	if ip := net.ParseIP(raw); ip != nil {
		return ip.String()
	}
	return ""
}
