package api

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

func TestParseVerifyMetas(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []VerifyMeta
	}{
		{
			name: "basic double quotes",
			raw:  `<meta name="google-site-verification" content="abc123_-.">`,
			want: []VerifyMeta{{Name: "google-site-verification", Content: "abc123_-."}},
		},
		{
			name: "unordered attributes and single quotes",
			raw:  `<meta content='ms-token-456' name='msvalidate.01'>`,
			want: []VerifyMeta{{Name: "msvalidate.01", Content: "ms-token-456"}},
		},
		{
			name: "name case preserved and p domain verify",
			raw:  `<meta name="P:Domain_Verify" content="Token+/=9">`,
			want: []VerifyMeta{{Name: "P:Domain_Verify", Content: "Token+/=9"}},
		},
		{
			name: "non meta lines ignored",
			raw: strings.Join([]string{
				`<title>not meta</title>`,
				`google-site-verification`,
				`<link rel="canonical" href="/">`,
				`<meta name="google-site-verification" content="unclosed>`,
			}, "\n"),
			want: []VerifyMeta{},
		},
		{
			name: "inline multiple tags on one line",
			raw:  `<meta name="google-site-verification" content="g-token"><meta content="b-token" name="msvalidate.01" />`,
			want: []VerifyMeta{
				{Name: "google-site-verification", Content: "g-token"},
				{Name: "msvalidate.01", Content: "b-token"},
			},
		},
		{
			name: "pasted head snippet with multi-line attributes",
			raw:  "<head>\n<meta\n  name=\"baidu-site-verification\"\n  content=\"codeva-abc\"\n>\n<meta name=\"description\" content=\"x\">\n</head>",
			want: []VerifyMeta{{Name: "baidu-site-verification", Content: "codeva-abc"}},
		},
		{
			name: "http-equiv charset property ignored",
			raw: strings.Join([]string{
				`<meta http-equiv="refresh" content="0">`,
				`<meta charset="utf-8">`,
				`<meta property="og:title" content="x">`,
				`<meta name="google-site-verification" property="og:title" content="bad-token">`,
			}, "\n"),
			want: []VerifyMeta{},
		},
		{
			name: "invalid name and content ignored",
			raw: strings.Join([]string{
				`<meta name="description" content="not-verify">`,
				`<meta name="google site verification" content="bad">`,
				`<meta name="google-site-verification" content="">`,
				`<meta name="google-site-verification" content="a<b">`,
				`<meta name="google-site-verification" content="a b">`,
				`<meta name="baidu-site-verification" content="` + strings.Repeat("x", 513) + `">`,
			}, "\n"),
			want: []VerifyMeta{},
		},
		{
			name: "dedupe latter overrides former",
			raw: strings.Join([]string{
				`<meta name="google-site-verification" content="first">`,
				`<meta name="msvalidate.01" content="ms-1">`,
				`<meta name="google-site-verification" content="second">`,
			}, "\n"),
			want: []VerifyMeta{
				{Name: "google-site-verification", Content: "second"},
				{Name: "msvalidate.01", Content: "ms-1"},
			},
		},
		{
			name: "self closing tag",
			raw:  `<META name="yandex-verification" content="yandex-token" />`,
			want: []VerifyMeta{{Name: "yandex-verification", Content: "yandex-token"}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseVerifyMetas(tc.raw)
			if len(got) != len(tc.want) {
				t.Fatalf("len = %d, want %d (%+v)", len(got), len(tc.want), got)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("item %d = %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}

	// 20 条上限。
	var lines []string
	for i := 0; i < 25; i++ {
		code := string(rune('a' + i))
		lines = append(lines, `<meta name="verify-`+code+`" content="tok-`+code+`">`)
	}
	got := ParseVerifyMetas(strings.Join(lines, "\n"))
	if len(got) != 20 {
		t.Fatalf("len = %d, want 20", len(got))
	}
	if got[0].Name != "verify-a" || got[19].Name != "verify-t" {
		t.Errorf("unexpected first/last: %+v / %+v", got[0], got[19])
	}
}

func TestVerifyMetaSettingsAndInjection(t *testing.T) {
	s, token := setupSubmissionServer(t)
	now := time.Now().Unix()
	art := &store.Article{
		Title: "验证标签文章", Slug: "verify-inject", MetaDescription: "描述",
		Status: "published", PublishedAt: sql.NullInt64{Int64: now, Valid: true},
		ContentMD: "正文内容", ReadingMinutes: 2,
	}
	if err := s.st.CreateArticle(art); err != nil {
		t.Fatal(err)
	}

	raw := strings.Join([]string{
		`<meta name="google-site-verification" content="google-token-123">`,
		`<meta content='ms-token-456' name='msvalidate.01'>`,
		`<meta name="description" content="should-not-inject">`,
		`<b>raw-html</b>`,
	}, "\n")
	rec := doJSON(s, "PUT", "/api/v1/settings/site", map[string]any{"verify_meta": raw}, token)
	if rec.Code != 200 {
		t.Fatalf("put verify_meta code=%d body=%s", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if body["verify_meta"] != raw {
		t.Errorf("verify_meta = %v", body["verify_meta"])
	}
	metas, ok := body["verify_metas"].([]any)
	if !ok || len(metas) != 2 {
		t.Fatalf("verify_metas = %#v", body["verify_metas"])
	}
	first, _ := metas[0].(map[string]any)
	second, _ := metas[1].(map[string]any)
	if first["name"] != "google-site-verification" || first["content"] != "google-token-123" {
		t.Errorf("verify_metas[0] = %#v", first)
	}
	if second["name"] != "msvalidate.01" || second["content"] != "ms-token-456" {
		t.Errorf("verify_metas[1] = %#v", second)
	}

	rec = doJSON(s, "GET", "/api/v1/settings/site", nil, token)
	if rec.Code != 200 {
		t.Fatalf("get site settings code=%d", rec.Code)
	}
	if got := decodeBody(t, rec)["verify_meta"]; got != raw {
		t.Errorf("get verify_meta = %v", got)
	}

	wantHome := `<meta name="google-site-verification" content="google-token-123">`
	wantHome2 := `<meta name="msvalidate.01" content="ms-token-456">`
	for _, p := range []string{"/", "/blog/verify-inject"} {
		rec = doJSON(s, "GET", p, nil, "")
		if rec.Code != 200 {
			t.Fatalf("%s code=%d", p, rec.Code)
		}
		page := rec.Body.String()
		if !strings.Contains(page, wantHome) || !strings.Contains(page, wantHome2) {
			t.Errorf("%s missing injected verify metas", p)
		}
		for _, forbidden := range []string{"should-not-inject", "<b>raw-html</b>", "raw-html"} {
			if strings.Contains(page, forbidden) {
				t.Errorf("%s should not contain %q", p, forbidden)
			}
		}
	}

	for _, p := range []string{"/does-not-exist", "/blog/does-not-exist"} {
		rec = doJSON(s, "GET", p, nil, "")
		if rec.Code != 404 {
			t.Fatalf("%s code=%d, want 404", p, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "google-token-123") {
			t.Errorf("%s 404 page must not inject verify metas", p)
		}
	}

	// 超长（>4096 字节）400。
	rec = doJSON(s, "PUT", "/api/v1/settings/site", map[string]any{
		"verify_meta": strings.Repeat("x", 4097),
	}, token)
	if rec.Code != 400 {
		t.Errorf("oversized verify_meta code = %d", rec.Code)
	}
	if code := decodeBody(t, rec)["code"]; code != "invalid_verify_meta" {
		t.Errorf("oversized verify_meta code field = %v", code)
	}

	// 清空后不再注入，verify_metas 返回空数组而非 null。
	rec = doJSON(s, "PUT", "/api/v1/settings/site", map[string]any{"verify_meta": ""}, token)
	if rec.Code != 200 {
		t.Fatalf("clear verify_meta code=%d", rec.Code)
	}
	cleared := decodeBody(t, rec)
	if arr, ok := cleared["verify_metas"].([]any); !ok || len(arr) != 0 {
		t.Errorf("cleared verify_metas = %#v", cleared["verify_metas"])
	}
	rec = doJSON(s, "GET", "/", nil, "")
	if strings.Contains(rec.Body.String(), "google-token-123") {
		t.Error("cleared verify_meta should not be injected")
	}
}

func TestVerifyFilesLifecycle(t *testing.T) {
	s, token := setupSubmissionServer(t)

	rec := doJSON(s, "GET", "/api/v1/site/verify-files", nil, "")
	if rec.Code != 401 {
		t.Errorf("unauthenticated list code = %d", rec.Code)
	}

	rec = doJSON(s, "GET", "/api/v1/site/verify-files", nil, token)
	if rec.Code != 200 {
		t.Fatalf("list code=%d body=%s", rec.Code, rec.Body.String())
	}
	if items, ok := decodeBody(t, rec)["items"].([]any); !ok || len(items) != 0 {
		t.Errorf("initial items = %#v", decodeBody(t, rec)["items"])
	}

	// 非法文件名。
	badNames := []string{
		"", "../evil.html", "evil.exe", "a/b.html", ".hidden.html", "google..html",
		"-bad.html", "foo.php", "foo", strings.Repeat("a", 129) + ".html",
	}
	for _, name := range badNames {
		rec = doJSON(s, "POST", "/api/v1/site/verify-files", map[string]string{
			"name": name, "content": "ok",
		}, token)
		if rec.Code != 400 {
			t.Errorf("name %q code=%d, want 400", name, rec.Code)
			continue
		}
		if code := decodeBody(t, rec)["code"]; code != "invalid_filename" {
			t.Errorf("name %q code field = %v", name, code)
		}
	}

	// 非法内容。
	for _, content := range []string{"", strings.Repeat("a", 65537)} {
		rec = doJSON(s, "POST", "/api/v1/site/verify-files", map[string]string{
			"name": "google-test.html", "content": content,
		}, token)
		if rec.Code != 400 {
			t.Errorf("content len=%d code=%d, want 400", len(content), rec.Code)
			continue
		}
		if code := decodeBody(t, rec)["code"]; code != "invalid_content" {
			t.Errorf("content len=%d code field = %v", len(content), code)
		}
	}

	content1 := `<html>google-site-verification: google-test.html</html>`
	rec = doJSON(s, "POST", "/api/v1/site/verify-files", map[string]string{
		"name": "google-test.html", "content": content1,
	}, token)
	if rec.Code != 201 {
		t.Fatalf("create google-test.html code=%d body=%s", rec.Code, rec.Body.String())
	}
	item := decodeBody(t, rec)["item"].(map[string]any)
	if item["name"] != "google-test.html" || int(item["size"].(float64)) != len(content1) {
		t.Errorf("created item = %#v", item)
	}
	if item["content_type"] != "text/html; charset=utf-8" {
		t.Errorf("html content_type = %v", item["content_type"])
	}
	if item["url"] != "/google-test.html" {
		t.Errorf("relative url = %v", item["url"])
	}
	if ts, _ := item["updated_at"].(string); ts == "" {
		t.Error("missing updated_at")
	} else if _, err := time.Parse(time.RFC3339, ts); err != nil {
		t.Errorf("updated_at not RFC3339: %v", ts)
	}

	// 公开访问。
	rec = doJSON(s, "GET", "/google-test.html", nil, "")
	if rec.Code != 200 || rec.Body.String() != content1 {
		t.Fatalf("public google-test.html code=%d body=%q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("public content-type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=300" {
		t.Errorf("public cache-control = %q", cc)
	}
	if xct := rec.Header().Get("X-Content-Type-Options"); xct != "nosniff" {
		t.Errorf("nosniff header = %q", xct)
	}

	// 覆盖上传：200，updated_at 更新。
	if _, err := s.st.DB().Exec(`UPDATE verify_files SET created_at = created_at - 100, updated_at = created_at - 100 WHERE name = ?`, "google-test.html"); err != nil {
		t.Fatal(err)
	}
	content2 := `<html>overwritten</html>`
	rec = doJSON(s, "POST", "/api/v1/site/verify-files", map[string]string{
		"name": "google-test.html", "content": content2,
	}, token)
	if rec.Code != 200 {
		t.Fatalf("overwrite code=%d body=%s", rec.Code, rec.Body.String())
	}
	f, err := s.st.GetVerifyFile("google-test.html")
	if err != nil {
		t.Fatal(err)
	}
	if string(f.Content) != content2 || f.UpdatedAt <= f.CreatedAt {
		t.Errorf("overwrite file = %+v content=%q", f, string(f.Content))
	}
	rec = doJSON(s, "GET", "/google-test.html", nil, "")
	if rec.Code != 200 || rec.Body.String() != content2 {
		t.Errorf("public after overwrite code=%d body=%q", rec.Code, rec.Body.String())
	}

	// xml / txt 文件与 content_type。
	for _, tc := range []struct {
		name    string
		content string
		ct      string
	}{
		{"BingSiteAuth.xml", `<users><user>123</user></users>`, "application/xml; charset=utf-8"},
		{"so_verify_abc.txt", "so-token", "text/plain; charset=utf-8"},
	} {
		rec = doJSON(s, "POST", "/api/v1/site/verify-files", map[string]string{
			"name": tc.name, "content": tc.content,
		}, token)
		if rec.Code != 201 {
			t.Fatalf("create %s code=%d", tc.name, rec.Code)
		}
		it := decodeBody(t, rec)["item"].(map[string]any)
		if it["content_type"] != tc.ct {
			t.Errorf("%s content_type = %v", tc.name, it["content_type"])
		}
	}

	// 设置 site.url 后列表 url 为绝对地址，按 name 排序。
	if err := s.st.SetSetting("site.url", "https://polaris.example.com/"); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(s, "GET", "/api/v1/site/verify-files", nil, token)
	if rec.Code != 200 {
		t.Fatalf("list code=%d", rec.Code)
	}
	items := decodeBody(t, rec)["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("list len = %d", len(items))
	}
	wantNames := []string{"BingSiteAuth.xml", "google-test.html", "so_verify_abc.txt"}
	for i, want := range wantNames {
		it := items[i].(map[string]any)
		if it["name"] != want {
			t.Errorf("items[%d].name = %v, want %s", i, it["name"], want)
		}
		if it["url"] != "https://polaris.example.com/"+want {
			t.Errorf("items[%d].url = %v", i, it["url"])
		}
	}

	// 删除。
	rec = doJSON(s, "DELETE", "/api/v1/site/verify-files/google-test.html", nil, token)
	if rec.Code != 204 {
		t.Fatalf("delete code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("delete 204 should have empty body, got %q", rec.Body.String())
	}
	rec = doJSON(s, "GET", "/google-test.html", nil, "")
	if rec.Code != 404 {
		t.Errorf("deleted file public code = %d", rec.Code)
	}
	rec = doJSON(s, "DELETE", "/api/v1/site/verify-files/google-test.html", nil, token)
	if rec.Code != 404 {
		t.Errorf("delete missing code = %d", rec.Code)
	}
	if code := decodeBody(t, rec)["code"]; code != "not_found" {
		t.Errorf("delete missing code field = %v", code)
	}
	rec = doJSON(s, "GET", "/api/v1/site/verify-files", nil, token)
	if got := len(decodeBody(t, rec)["items"].([]any)); got != 2 {
		t.Errorf("items after delete = %d, want 2", got)
	}
}

func TestBingSiteAuthFallbackToVerifyFile(t *testing.T) {
	s, token := setupSubmissionServer(t)

	rec := doJSON(s, "GET", "/BingSiteAuth.xml", nil, "")
	if rec.Code != 404 {
		t.Fatalf("initial BingSiteAuth code = %d", rec.Code)
	}

	uploaded := `<users><user>UPLOADED</user></users>`
	rec = doJSON(s, "POST", "/api/v1/site/verify-files", map[string]string{
		"name": "BingSiteAuth.xml", "content": uploaded,
	}, token)
	if rec.Code != 201 {
		t.Fatalf("upload BingSiteAuth.xml code=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = doJSON(s, "GET", "/BingSiteAuth.xml", nil, "")
	if rec.Code != 200 || rec.Body.String() != uploaded {
		t.Fatalf("fallback BingSiteAuth code=%d body=%q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/xml; charset=utf-8" {
		t.Errorf("fallback content-type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=300" {
		t.Errorf("fallback cache-control = %q", cc)
	}

	manual := `<users><user>MANUAL</user></users>`
	rec = doJSON(s, "PUT", "/api/v1/settings/site", map[string]any{"bing_site_auth": manual}, token)
	if rec.Code != 200 {
		t.Fatalf("put bing_site_auth code=%d", rec.Code)
	}
	rec = doJSON(s, "GET", "/BingSiteAuth.xml", nil, "")
	if rec.Code != 200 || rec.Body.String() != manual {
		t.Errorf("manual should take priority: code=%d body=%q", rec.Code, rec.Body.String())
	}

	rec = doJSON(s, "PUT", "/api/v1/settings/site", map[string]any{"bing_site_auth": ""}, token)
	if rec.Code != 200 {
		t.Fatalf("clear bing_site_auth code=%d", rec.Code)
	}
	rec = doJSON(s, "GET", "/BingSiteAuth.xml", nil, "")
	if rec.Code != 200 || rec.Body.String() != uploaded {
		t.Errorf("fallback after clear code=%d body=%q", rec.Code, rec.Body.String())
	}

	rec = doJSON(s, "DELETE", "/api/v1/site/verify-files/BingSiteAuth.xml", nil, token)
	if rec.Code != 204 {
		t.Fatalf("delete uploaded BingSiteAuth.xml code=%d", rec.Code)
	}
	rec = doJSON(s, "GET", "/BingSiteAuth.xml", nil, "")
	if rec.Code != 404 {
		t.Errorf("BingSiteAuth after delete code = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Errorf("BingSiteAuth missing content-type = %q", ct)
	}
}

func TestRootFileRoutingAndStaticPrecedence(t *testing.T) {
	s, token := setupSubmissionServer(t)
	key := s.st.StringSetting("submit.indexnow_key", "")

	rec := doJSON(s, "POST", "/api/v1/site/verify-files", map[string]string{
		"name": "google-root.html", "content": "root-file-content",
	}, token)
	if rec.Code != 201 {
		t.Fatalf("create verify file code=%d", rec.Code)
	}

	// 静态路由不被 /{file} 抢占。
	for _, tc := range []struct {
		path string
		code int
	}{
		{"/admin", 200},
		{"/admin/articles/1", 200},
		{"/robots.txt", 200},
		{"/sitemap.xml", 200},
		{"/llms.txt", 200},
		{"/t.js", 200},
		{"/indexnow.txt", 200},
		{"/indexnow-key.txt", 200},
		{"/" + key + ".txt", 200},
		{"/api/v1/system/status", 200},
		{"/api/v1/nope", 404},
		{"/login", 301},
		{"/settings/ai", 301},
		{"/google-root.html", 200},
		{"/unknown-root-file", 404},
		{"/blog/missing", 404},
	} {
		rec := doJSON(s, "GET", tc.path, nil, "")
		if rec.Code != tc.code {
			t.Errorf("%s code = %d, want %d", tc.path, rec.Code, tc.code)
		}
	}

	rec = doJSON(s, "GET", "/unknown-root-file", nil, "")
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("unknown root content-type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "404") {
		t.Errorf("unknown root should return 404 HTML page")
	}
	if xt := rec.Header().Get("X-Robots-Tag"); !strings.Contains(xt, "noindex") {
		t.Errorf("unknown root x-robots-tag = %q", xt)
	}

	// HEAD 允许且不返回正文。
	req := httptest.NewRequest("HEAD", "/google-root.html", nil)
	headRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(headRec, req)
	if headRec.Code != 200 {
		t.Errorf("HEAD verify file code = %d", headRec.Code)
	}
	if headRec.Body.Len() != 0 {
		t.Errorf("HEAD verify file should have empty body, got %q", headRec.Body.String())
	}
	if ct := headRec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("HEAD verify content-type = %q", ct)
	}

	// 非 GET/HEAD 不允许。
	req = httptest.NewRequest("POST", "/google-root.html", strings.NewReader("x"))
	methodRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(methodRec, req)
	if methodRec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST root file code = %d, want 405", methodRec.Code)
	}
}
