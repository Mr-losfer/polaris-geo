package ai

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeBaseURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "https://api.openai.com/v1"},
		{"https://api.xxx.com", "https://api.xxx.com/v1"},
		{"https://api.xxx.com/", "https://api.xxx.com/v1"},
		{"https://api.xxx.com/v1", "https://api.xxx.com/v1"},
		{"https://api.xxx.com/v1/", "https://api.xxx.com/v1"},
		{"https://api.xxx.com/v1/chat/completions", "https://api.xxx.com/v1"},
		{"https://api.xxx.com/v1/chat/completions/", "https://api.xxx.com/v1"},
		{"https://api.xxx.com/openai/v1", "https://api.xxx.com/openai/v1"},
		{"https://api.xxx.com/openai/v1/chat/completions", "https://api.xxx.com/openai/v1"},
		{"api.xxx.com/v1", "https://api.xxx.com/v1"},
		{"http://localhost:11434/v1", "http://localhost:11434/v1"},
	}
	for _, tc := range cases {
		if got := NormalizeBaseURL(tc.in); got != tc.want {
			t.Errorf("NormalizeBaseURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseOutputVariants(t *testing.T) {
	valid := `{"title":"GEO 入门指南","slug":"GEO 入门 Guide!","meta_description":"m","excerpt":"e","content_md":"## 什么是 GEO？\n\nGEO 是……","faq":[{"q":"Q1","a":"A1"},{"q":"","a":"skip"}],"target_url":"/contact"}`
	cases := []struct {
		name      string
		raw       string
		wantTitle string
		wantSlug  string
		wantFAQ   int
		wantErr   bool
	}{
		{"plain-json", valid, "GEO 入门指南", "geo-guide", 1, false},
		{"fenced-json", "```json\n" + valid + "\n```", "GEO 入门指南", "geo-guide", 1, false},
		{"chatter-around", "好的，以下是文章：\n" + valid + "\n希望有帮助。", "GEO 入门指南", "geo-guide", 1, false},
		{"fallback-plain", "这不是 JSON 只是一段正文内容。", "目标关键词", "", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseOutput(tc.raw, "目标关键词")
			if got.Title != tc.wantTitle {
				t.Errorf("title = %q, want %q", got.Title, tc.wantTitle)
			}
			if got.Slug != tc.wantSlug {
				t.Errorf("slug = %q, want %q", got.Slug, tc.wantSlug)
			}
			if len(got.FAQ) != tc.wantFAQ {
				t.Errorf("faq len = %d, want %d", len(got.FAQ), tc.wantFAQ)
			}
			if (got.ParseError != "") != tc.wantErr {
				t.Errorf("parse error = %q, wantErr=%v", got.ParseError, tc.wantErr)
			}
			if got.ContentMD == "" {
				t.Errorf("content_md must not be empty")
			}
		})
	}
}

func TestWordCountAndReading(t *testing.T) {
	total, cjk, latin := CountWords("GEO 是生成式引擎优化，hello world 123。")
	if cjk != 8 {
		t.Errorf("cjk = %d, want 8", cjk)
	}
	if latin != 4 {
		t.Errorf("latin = %d, want 4", latin)
	}
	if total != cjk+latin {
		t.Errorf("total = %d, want %d", total, cjk+latin)
	}
	if got := ReadingMinutes(0, 0); got != 0 {
		t.Errorf("zero reading minutes = %d", got)
	}
	if got := ReadingMinutes(1, 0); got != 1 {
		t.Errorf("tiny reading minutes = %d, want 1", got)
	}
	if got := ReadingMinutes(800, 0); got != 2 {
		t.Errorf("800 cjk reading minutes = %d, want 2", got)
	}
	if got := ReadingMinutes(0, 401); got != 3 {
		t.Errorf("401 words reading minutes = %d, want 3", got)
	}
}

func TestRenderMarkdownSafety(t *testing.T) {
	html := RenderMarkdown("## 标题\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n<script>alert(1)</script>\n")
	if !strings.Contains(html, "<table>") {
		t.Errorf("GFM table not rendered: %s", html)
	}
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Errorf("unsafe raw HTML must not be rendered: %s", html)
	}
}

func TestBuildSchema(t *testing.T) {
	schema := BuildSchema(SchemaInput{
		Title: "标题", Description: "描述", Slug: "my-slug", SiteURL: "https://example.com/",
		SiteName: "站点", Keyword: "关键词", FAQ: []FAQItem{{Q: "Q", A: "A"}},
		PublishedAt: 1700000000, UpdatedAt: 1700000100,
	})
	if schema["@context"] != "https://schema.org" {
		t.Fatalf("missing @context")
	}
	graph, ok := schema["@graph"].([]any)
	if !ok || len(graph) != 3 {
		t.Fatalf("graph = %#v", schema["@graph"])
	}
	types := []string{}
	for _, item := range graph {
		m := item.(map[string]any)
		types = append(types, m["@type"].(string))
	}
	if strings.Join(types, ",") != "Article,FAQPage,BreadcrumbList" {
		t.Errorf("types = %v", types)
	}
	b, err := json.Marshal(schema)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "https://example.com/blog/my-slug") {
		t.Errorf("canonical url missing in schema")
	}
}

func TestRenderSystemPrompt(t *testing.T) {
	out := RenderSystemPrompt("K={{keyword}} B={{brand}} X={{unknown}}", PromptVars{Keyword: "GEO", Brand: "北极星"})
	if !strings.Contains(out, "K=GEO") || !strings.Contains(out, "B=北极星") || !strings.Contains(out, "{{unknown}}") {
		t.Errorf("prompt = %q", out)
	}
	if def := RenderSystemPrompt("", PromptVars{Keyword: "GEO"}); !strings.Contains(def, "GEO") || !strings.Contains(def, "JSON") {
		t.Errorf("default prompt not rendered: %q", def)
	}
}

func TestReasoningTruncationDiagnostics(t *testing.T) {
	// Reasoning models emit reasoning_content and may exhaust max_tokens before content.
	nonStream := `{"choices":[{"finish_reason":"length","message":{"reasoning_content":"thinking...","content":""}}]}`
	if _, err := parseNonStream(strings.NewReader(nonStream), nil); err == nil || !strings.Contains(err.Error(), "max_tokens") {
		t.Fatalf("expected max_tokens diagnostic for non-stream, got %v", err)
	}
	stream := ": heartbeat\n\n" +
		`data: {"choices":[{"delta":{"reasoning_content":"thinking"},"finish_reason":null}]}` + "\n\n" +
		`data: {"choices":[{"delta":{},"finish_reason":"length"}]}` + "\n\n" +
		"data: [DONE]\n\n"
	if _, err := (&Client{}).parseStream(strings.NewReader(stream), nil); err == nil || !strings.Contains(err.Error(), "max_tokens") {
		t.Fatalf("expected max_tokens diagnostic for stream, got %v", err)
	}
	// Heartbeat + reasoning deltas followed by real content must yield only content.
	okStream := ": heartbeat\n\n" +
		`data: {"choices":[{"delta":{"reasoning_content":"internal"},"finish_reason":null}]}` + "\n\n" +
		`data: {"choices":[{"delta":{"content":"hello"},"finish_reason":null}]}` + "\n\n" +
		`data: {"choices":[{"delta":{},"finish_reason":"stop"}]}` + "\n\n" +
		"data: [DONE]\n\n"
	var got string
	out, err := (&Client{}).parseStream(strings.NewReader(okStream), func(d string) { got += d })
	if err != nil || out != "hello" || got != "hello" {
		t.Fatalf("expected only content hello, got out=%q cb=%q err=%v", out, got, err)
	}
}
