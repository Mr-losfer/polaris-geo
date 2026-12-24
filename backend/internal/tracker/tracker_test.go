package tracker

import "testing"

const (
	tSite      = "polaris.example.com"
	tUAChrome  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"
	tUAMobile  = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1"
	tUATablet  = "Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1"
	tUATablet2 = "Mozilla/5.0 (Linux; Android 13; SM-X700) AppleWebKit/537.36 Chrome/120.0 Safari/537.36"
	tUABot     = "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"
)

type classifyCase struct {
	name    string
	referer string
	ua      string
	utm     string
	wantSrc string
	wantEng string
	wantDev string
	wantBot bool
}

func TestClassifyAI(t *testing.T) {
	cases := []classifyCase{
		{"chatgpt", "https://chatgpt.com/c/abc", tUAChrome, "", "ai", "ChatGPT", "desktop", false},
		{"openai", "https://chat.openai.com/", tUAChrome, "", "ai", "ChatGPT", "desktop", false},
		{"perplexity", "https://www.perplexity.ai/search?q=geo", tUAChrome, "", "ai", "Perplexity", "desktop", false},
		{"gemini", "https://gemini.google.com/app", tUAChrome, "", "ai", "Gemini", "desktop", false},
		{"claude", "https://claude.ai/chat", tUAChrome, "", "ai", "Claude", "desktop", false},
		{"copilot-bing", "https://www.bing.com/chat?q=hi", tUAChrome, "", "ai", "Copilot", "desktop", false},
		{"copilot-ms", "https://copilot.microsoft.com/", tUAChrome, "", "ai", "Copilot", "desktop", false},
		{"doubao", "https://www.doubao.com/chat/", tUAChrome, "", "ai", "\u8c46\u5305", "desktop", false},
		{"kimi-cn", "https://kimi.moonshot.cn/chat", tUAChrome, "", "ai", "Kimi", "desktop", false},
		{"kimi-com", "https://kimi.com/", tUAChrome, "", "ai", "Kimi", "desktop", false},
		{"deepseek", "https://chat.deepseek.com/", tUAChrome, "", "ai", "DeepSeek", "desktop", false},
		{"yuanbao", "https://yuanbao.tencent.com/chat", tUAChrome, "", "ai", "\u817e\u8baf\u5143\u5b9d", "desktop", false},
		{"yiyan", "https://yiyan.baidu.com/", tUAChrome, "", "ai", "\u6587\u5fc3\u4e00\u8a00", "desktop", false},
		{"tongyi", "https://tongyi.aliyun.com/qianwen", tUAChrome, "", "ai", "\u901a\u4e49\u5343\u95ee", "desktop", false},
		{"metaso", "https://metaso.cn/", tUAChrome, "", "ai", "\u79d8\u5854", "desktop", false},
		{"grok", "https://grok.com/", tUAChrome, "", "ai", "Grok", "desktop", false},
		{"grok-xai", "https://x.ai/", tUAChrome, "", "ai", "Grok", "desktop", false},
	}
	runClassifyCases(t, cases)
}

func TestClassifySearch(t *testing.T) {
	cases := []classifyCase{
		{"google", "https://www.google.com/search?q=geo", tUAChrome, "", "search", "Google", "desktop", false},
		{"google-hk", "https://www.google.com.hk/search?q=geo", tUAChrome, "", "search", "Google", "desktop", false},
		{"google-jp", "https://google.co.jp/search?q=geo", tUAChrome, "", "search", "Google", "desktop", false},
		{"bing", "https://www.bing.com/search?q=geo", tUAChrome, "", "search", "Bing", "desktop", false},
		{"baidu", "https://www.baidu.com/s?wd=geo", tUAChrome, "", "search", "\u767e\u5ea6", "desktop", false},
		{"so360", "https://www.so.com/s?q=geo", tUAChrome, "", "search", "360", "desktop", false},
		{"sogou", "https://www.sogou.com/web?query=geo", tUAChrome, "", "search", "\u641c\u72d7", "desktop", false},
		{"yandex", "https://yandex.ru/search/?text=geo", tUAChrome, "", "search", "Yandex", "desktop", false},
		{"duckduckgo", "https://duckduckgo.com/?q=geo", tUAChrome, "", "search", "DuckDuckGo", "desktop", false},
		{"naver", "https://search.naver.com/search.naver?query=geo", tUAChrome, "", "search", "Naver", "desktop", false},
		{"ecosia", "https://www.ecosia.org/search?q=geo", tUAChrome, "", "search", "Ecosia", "desktop", false},
	}
	runClassifyCases(t, cases)
}

func runClassifyCases(t *testing.T, cases []classifyCase) {
	t.Helper()
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got := Classify(tc.referer, tc.ua, tc.utm, tSite)
			if got.Source != tc.wantSrc || got.Engine != tc.wantEng || got.Device != tc.wantDev || got.Bot != tc.wantBot {
				t.Fatalf("got source=%q engine=%q device=%q bot=%v; want source=%q engine=%q device=%q bot=%v",
					got.Source, got.Engine, got.Device, got.Bot, tc.wantSrc, tc.wantEng, tc.wantDev, tc.wantBot)
			}
		})
	}
}
