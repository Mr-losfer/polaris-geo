package tracker

import "testing"

func TestClassifySocial(t *testing.T) {
	cases := []classifyCase{
		{"weibo", "https://weibo.com/1/abc", tUAChrome, "", "social", "", "desktop", false},
		{"wechat", "https://mp.weixin.qq.com/s/xyz", tUAMobile, "", "social", "", "mobile", false},
		{"zhihu", "https://www.zhihu.com/question/1", tUAChrome, "", "social", "", "desktop", false},
		{"xiaohongshu", "https://www.xiaohongshu.com/explore", tUAMobile, "", "social", "", "mobile", false},
		{"douyin", "https://www.douyin.com/video/1", tUAMobile, "", "social", "", "mobile", false},
		{"x", "https://x.com/someone/status/1", tUAChrome, "", "social", "", "desktop", false},
		{"twitter", "https://twitter.com/someone", tUAChrome, "", "social", "", "desktop", false},
		{"linkedin", "https://www.linkedin.com/feed/", tUAChrome, "", "social", "", "desktop", false},
		{"reddit", "https://www.reddit.com/r/go/", tUAChrome, "", "social", "", "desktop", false},
		{"youtube", "https://www.youtube.com/watch?v=1", tUAChrome, "", "social", "", "desktop", false},
		{"bilibili", "https://www.bilibili.com/video/BV1", tUAChrome, "", "social", "", "desktop", false},
	}
	runClassifyCases(t, cases)
}

func TestClassifyDirectExternalUTM(t *testing.T) {
	cases := []classifyCase{
		{"direct-no-ref", "", tUAChrome, "", "direct", "", "desktop", false},
		{"direct-self", "https://polaris.example.com/blog/a", tUAChrome, "", "direct", "", "desktop", false},
		{"direct-self-www", "https://www.polaris.example.com/blog/a", tUAChrome, "", "direct", "", "desktop", false},
		{"external", "https://news.ycombinator.com/item?id=1", tUAChrome, "", "external", "news.ycombinator.com", "desktop", false},
		{"external-port", "https://blog.other.org:8443/post", tUAChrome, "", "external", "blog.other.org", "desktop", false},
		{"utm-ai-domain", "", tUAChrome, "chatgpt.com", "ai", "ChatGPT", "desktop", false},
		{"utm-search-alias", "", tUAChrome, "google", "search", "Google", "desktop", false},
		{"utm-social-alias", "", tUAChrome, "wechat", "social", "", "desktop", false},
		{"utm-external", "", tUAChrome, "newsletter", "external", "newsletter", "desktop", false},
		{"utm-ignored-when-referer", "https://www.baidu.com/s?wd=1", tUAChrome, "chatgpt.com", "search", "\u767e\u5ea6", "desktop", false},
	}
	runClassifyCases(t, cases)
}

func TestClassifyDevicesAndBots(t *testing.T) {
	cases := []classifyCase{
		{"device-mobile", "", tUAMobile, "", "direct", "", "mobile", false},
		{"device-ipad", "", tUATablet, "", "direct", "", "tablet", false},
		{"device-android-tablet", "", tUATablet2, "", "direct", "", "tablet", false},
		{"device-bot", "https://www.google.com/", tUABot, "", "search", "Google", "bot", true},
		{"device-empty", "", "", "", "direct", "", "other", false},
	}
	runClassifyCases(t, cases)
	bots := []string{
		"Googlebot/2.1",
		"bingbot/2.0",
		"Baiduspider/2.0",
		"Mozilla/5.0 (compatible; YandexBot/3.0)",
		"Twitterbot/1.0",
		"facebookexternalhit/1.1",
		"HeadlessChrome/120.0",
		"curl/8.4.0",
		"Mozilla/5.0 (compatible; SomeCrawler)",
	}
	for _, ua := range bots {
		if !IsBotUA(ua) {
			t.Errorf("IsBotUA(%q) = false, want true", ua)
		}
	}
	notBots := []string{"", tUAChrome, tUAMobile, tUATablet}
	for _, ua := range notBots {
		if IsBotUA(ua) {
			t.Errorf("IsBotUA(%q) = true, want false", ua)
		}
	}
}

func TestHashIPAndExtractIP(t *testing.T) {
	h1 := HashIP("203.0.113.9", "salt-a")
	h2 := HashIP("203.0.113.9", "salt-a")
	h3 := HashIP("203.0.113.9", "salt-b")
	if len(h1) != 16 {
		t.Fatalf("hash length = %d, want 16", len(h1))
	}
	if h1 != h2 {
		t.Fatalf("same input must produce same hash")
	}
	if h1 == h3 {
		t.Fatalf("different salt must produce different hash")
	}
	hdr := map[string]string{"X-Forwarded-For": "198.51.100.7, 10.0.0.1", "X-Real-IP": "192.0.2.5"}
	if got := ExtractIP("172.17.0.1:5555", hdr, true); got != "198.51.100.7" {
		t.Errorf("trust proxy ip = %q", got)
	}
	if got := ExtractIP("172.17.0.1:5555", hdr, false); got != "172.17.0.1" {
		t.Errorf("untrusted ip = %q", got)
	}
	hdr2 := map[string]string{"X-Real-IP": "192.0.2.5"}
	if got := ExtractIP("172.17.0.1:5555", hdr2, true); got != "192.0.2.5" {
		t.Errorf("x-real-ip = %q", got)
	}
}
