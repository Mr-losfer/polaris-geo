package api

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/config"
	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

func TestPublicHomePage(t *testing.T) {
	s := newTestServer(t)
	if err := s.st.EnsureDefaults(config.DefaultSettings("Mr-losfer/polaris-geo")); err != nil {
		t.Fatal(err)
	}
	if err := s.st.SetSettings(map[string]string{
		"site.url":         "https://polaris.example.com",
		"site.description": "面向品牌的 GEO 增长平台",
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	pub := &store.Article{
		Title: "已发布文章标题", Slug: "published-home", Excerpt: strings.Repeat("摘要", 80),
		Status: "published", PublishedAt: sql.NullInt64{Int64: now, Valid: true},
		ReadingMinutes: 4, ContentMD: "正文内容",
	}
	if err := s.st.CreateArticle(pub); err != nil {
		t.Fatal(err)
	}
	draft := &store.Article{Title: "草稿不应出现", Slug: "draft-home", Status: "draft"}
	if err := s.st.CreateArticle(draft); err != nil {
		t.Fatal(err)
	}

	rec := doJSON(s, "GET", "/", nil, "")
	if rec.Code != 200 {
		t.Fatalf("home code = %d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("content-type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=120" {
		t.Errorf("cache-control = %q", cc)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`application/ld+json`, `"@graph"`, `"WebSite"`, `"Organization"`, `"WebPage"`,
		`"inLanguage":"zh-CN"`, `已发布文章标题`, `href="/blog/published-home"`,
		`https://polaris.example.com/`, `href="https://polaris.example.com/llms.txt"`,
		`src="/t.js"`, `进入后台`, `面向品牌的 GEO 增长平台`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("home page missing %q", want)
		}
	}
	if strings.Contains(body, "草稿不应出现") {
		t.Error("draft article should not appear on home page")
	}
	if strings.Contains(body, strings.Repeat("摘要", 80)) {
		t.Error("excerpt should be truncated to 120 runes")
	}
	for _, forbidden := range []string{"polaris.token", "<form", "/assets/", `id="root"`} {
		if strings.Contains(body, forbidden) {
			t.Errorf("home page should not contain %q", forbidden)
		}
	}

	// 关闭追踪后不注入 /t.js。
	if err := s.st.SetSetting("site.tracking_enabled", "false"); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(s, "GET", "/", nil, "")
	if rec.Code != 200 {
		t.Fatalf("home code (tracking off) = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `src="/t.js"`) {
		t.Error("t.js should not be injected when tracking is disabled")
	}
}

func TestPublicHomeEmpty(t *testing.T) {
	s := newTestServer(t)
	rec := doJSON(s, "GET", "/", nil, "")
	if rec.Code != 200 {
		t.Fatalf("empty home code = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "暂无已发布文章") {
		t.Error("empty home should show placeholder")
	}
	if !strings.Contains(body, defaultHomeDescription) {
		t.Error("empty home should fall back to default description")
	}
	if !strings.Contains(body, "<title>Polaris GEO</title>") {
		t.Error("missing default title")
	}
}

func TestAdminEntryAndLegacyRedirects(t *testing.T) {
	s := newTestServer(t)
	for _, p := range []string{"/admin", "/admin/", "/admin/articles/1", "/admin/login", "/admin/settings/ai", "/admin/assets/missing.js"} {
		rec := doJSON(s, "GET", p, nil, "")
		if rec.Code != 200 {
			t.Fatalf("%s code = %d", p, rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-cache") {
			t.Errorf("%s cache-control = %q", p, cc)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `id="root"`) && !strings.Contains(body, "前端资源尚未构建") {
			t.Errorf("%s should return SPA index.html or build hint, got %q", p, body)
		}
	}

	rec := doJSON(s, "GET", "/unknown-path", nil, "")
	if rec.Code != 404 {
		t.Errorf("unknown path code = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `id="root"`) {
		t.Error("unknown path must not fall back to index.html")
	}

	redirects := map[string]string{
		"/login":             "/admin/login",
		"/articles":          "/admin/articles",
		"/articles/3?x=1":    "/admin/articles/3?x=1",
		"/keywords":          "/admin/keywords",
		"/links":             "/admin/links",
		"/analytics":         "/admin/analytics",
		"/submissions":       "/admin/submissions",
		"/settings":          "/admin/settings",
		"/settings/ai":       "/admin/settings/ai",
		"/settings/update?a": "/admin/settings/update?a",
	}
	for from, want := range redirects {
		rec := doJSON(s, "GET", from, nil, "")
		if rec.Code != 301 {
			t.Errorf("%s code = %d, want 301", from, rec.Code)
		}
		if got := rec.Header().Get("Location"); got != want {
			t.Errorf("%s location = %q, want %q", from, got, want)
		}
	}
}

func TestIndexNowFixedPathsAndKey(t *testing.T) {
	s, token := setupSubmissionServer(t)
	key := s.st.StringSetting("submit.indexnow_key", "")
	if key == "" {
		t.Fatal("expected generated indexnow key")
	}
	for _, p := range []string{"/indexnow.txt", "/indexnow-key.txt"} {
		rec := doJSON(s, "GET", p, nil, "")
		if rec.Code != 200 || rec.Body.String() != key {
			t.Errorf("%s code=%d body=%q", p, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
			t.Errorf("%s content-type = %q", p, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=3600" {
			t.Errorf("%s cache-control = %q", p, cc)
		}
	}
	rec := doJSON(s, "GET", "/"+key+".txt", nil, "")
	if rec.Code != 200 || rec.Body.String() != key {
		t.Errorf("/<key>.txt code=%d body=%q", rec.Code, rec.Body.String())
	}

	if err := s.st.SetSetting("site.url", "https://polaris.example.com"); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(s, "GET", "/api/v1/settings/submissions", nil, token)
	if rec.Code != 200 {
		t.Fatalf("submissions settings code = %d", rec.Code)
	}
	if loc := decodeBody(t, rec)["indexnow_key_location"]; loc != "https://polaris.example.com/indexnow.txt" {
		t.Errorf("indexnow_key_location = %v", loc)
	}

	if err := s.st.SetSetting("submit.indexnow_key", ""); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/indexnow.txt", "/indexnow-key.txt"} {
		rec := doJSON(s, "GET", p, nil, "")
		if rec.Code != 404 {
			t.Errorf("%s with empty key code = %d", p, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
			t.Errorf("%s empty key content-type = %q", p, ct)
		}
	}
	rec = doJSON(s, "GET", "/"+key+".txt", nil, "")
	if rec.Code != 404 {
		t.Errorf("/<key>.txt with empty key code = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("/<key>.txt empty key content-type = %q", ct)
	}
}

func TestBingSiteAuthXML(t *testing.T) {
	s, token := setupSubmissionServer(t)

	rec := doJSON(s, "GET", "/BingSiteAuth.xml", nil, "")
	if rec.Code != 404 {
		t.Errorf("unconfigured BingSiteAuth code = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Errorf("unconfigured BingSiteAuth content-type = %q", ct)
	}

	rec = doJSON(s, "GET", "/api/v1/settings/site", nil, token)
	if rec.Code != 200 {
		t.Fatalf("get site settings code = %d", rec.Code)
	}
	if _, ok := decodeBody(t, rec)["bing_site_auth"]; !ok {
		t.Error("site settings missing bing_site_auth field")
	}

	xmlContent := `<?xml version="1.0"?><users><user>ABC123</user></users>`
	rec = doJSON(s, "PUT", "/api/v1/settings/site", map[string]any{"bing_site_auth": xmlContent}, token)
	if rec.Code != 200 {
		t.Fatalf("put bing_site_auth code = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := decodeBody(t, rec)["bing_site_auth"]; got != xmlContent {
		t.Errorf("put response bing_site_auth = %v", got)
	}
	rec = doJSON(s, "GET", "/api/v1/settings/site", nil, token)
	if got := decodeBody(t, rec)["bing_site_auth"]; got != xmlContent {
		t.Errorf("get response bing_site_auth = %v", got)
	}

	rec = doJSON(s, "GET", "/BingSiteAuth.xml", nil, "")
	if rec.Code != 200 || rec.Body.String() != xmlContent {
		t.Errorf("BingSiteAuth code=%d body=%q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/xml; charset=utf-8" {
		t.Errorf("BingSiteAuth content-type = %q", ct)
	}

	rec = doJSON(s, "PUT", "/api/v1/settings/site", map[string]any{
		"bing_site_auth": strings.Repeat("x", 8193),
	}, token)
	if rec.Code != 400 {
		t.Errorf("oversized bing_site_auth code = %d", rec.Code)
	}

	rec = doJSON(s, "PUT", "/api/v1/settings/site", map[string]any{"bing_site_auth": ""}, token)
	if rec.Code != 200 {
		t.Fatalf("clear bing_site_auth code = %d", rec.Code)
	}
	rec = doJSON(s, "GET", "/BingSiteAuth.xml", nil, "")
	if rec.Code != 404 {
		t.Errorf("cleared BingSiteAuth code = %d", rec.Code)
	}
}
