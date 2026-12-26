package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/config"
	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
	"github.com/Mr-losfer/polaris-geo/backend/internal/submitter"
)

func setupSubmissionServer(t *testing.T) (*Server, string) {
	t.Helper()
	s := newTestServer(t)
	if err := s.st.EnsureDefaults(config.DefaultSettings("Mr-losfer/polaris-geo")); err != nil {
		t.Fatal(err)
	}
	if _, err := config.EnsureIndexNowKey(s.st); err != nil {
		t.Fatal(err)
	}
	rec := doJSON(s, "POST", "/api/v1/auth/setup", map[string]string{"username": "admin", "password": "secret123"}, "")
	if rec.Code != 200 {
		t.Fatalf("setup code=%d body=%s", rec.Code, rec.Body.String())
	}
	token, _ := decodeBody(t, rec)["token"].(string)
	return s, token
}

func waitSubmissionJob(t *testing.T, s *Server, token string, jobID int64) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rec := doJSON(s, "GET", fmt.Sprintf("/api/v1/submissions/jobs/%d", jobID), nil, token)
		if rec.Code != 200 {
			t.Fatalf("job status code=%d body=%s", rec.Code, rec.Body.String())
		}
		body := decodeBody(t, rec)
		if body["status"] == "done" || body["status"] == "failed" {
			return body
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("submission job did not finish in time")
	return nil
}

func TestSubmissionSettingsAndPublicKey(t *testing.T) {
	s, token := setupSubmissionServer(t)

	rec := doJSON(s, "GET", "/api/v1/settings/submissions", nil, token)
	if rec.Code != 200 {
		t.Fatalf("get settings code=%d body=%s", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	raw, _ := json.Marshal(body)
	settings := submissionsSettingsResponse{}
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	if !settings.AutoSubmitOnPublish || !settings.AutoSubmitOnUpdate || !settings.ScheduledRetry {
		t.Errorf("unexpected toggles: %+v", settings)
	}
	if len(settings.IndexNowKey) != 32 {
		t.Errorf("indexnow key = %q", settings.IndexNowKey)
	}
	if settings.BaiduJSScript != submitter.BaiduJSScript {
		t.Errorf("baidu_js_script = %q", settings.BaiduJSScript)
	}
	if len(settings.Engines) != 7 {
		t.Fatalf("engines len=%d", len(settings.Engines))
	}
	if settings.Engines[0].ID != "indexnow" || settings.Engines[1].ID != "baidu_js" {
		t.Errorf("engines order=%+v", settings.Engines)
	}
	if !settings.Engines[0].Enabled || !settings.Engines[1].Enabled {
		t.Error("zero-config engines should be enabled by default")
	}

	// 公开 key 文件：无认证、text/plain、内容与 key 一致。
	pub := doJSON(s, "GET", "/"+settings.IndexNowKey+".txt", nil, "")
	if pub.Code != 200 || pub.Body.String() != settings.IndexNowKey {
		t.Errorf("indexnow key file code=%d body=%q", pub.Code, pub.Body.String())
	}
	if ct := pub.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("content-type=%q", ct)
	}
	notFound := doJSON(s, "GET", "/wrongkey.txt", nil, "")
	if notFound.Code != 404 {
		t.Errorf("wrong key code=%d", notFound.Code)
	}

	// 凭据加密存储 + GET 只返回掩码；传掩码表示保留原值。
	const secretToken = "baidu-token-abcdefgh1234"
	rec = doJSON(s, "PUT", "/api/v1/settings/submissions", map[string]any{
		"scheduled_retry": false,
		"engines": map[string]any{
			"baidu_api": map[string]any{"enabled": true, "token": secretToken},
		},
	}, token)
	if rec.Code != 200 {
		t.Fatalf("put settings code=%d body=%s", rec.Code, rec.Body.String())
	}
	body = decodeBody(t, rec)
	if body["scheduled_retry"] != false {
		t.Errorf("scheduled_retry=%v", body["scheduled_retry"])
	}
	if strings.Contains(rec.Body.String(), secretToken) {
		t.Error("plain credential leaked in settings response")
	}
	engines, _ := body["engines"].([]any)
	var baidu map[string]any
	for _, e := range engines {
		m := e.(map[string]any)
		if m["id"] == "baidu_api" {
			baidu = m
		}
	}
	if baidu == nil || baidu["has_credential"] != true || baidu["credential_mask"] != "bai…1234" {
		t.Fatalf("baidu engine meta=%v", baidu)
	}
	if stored, ok, _ := s.st.GetSetting(submitter.KeyBaiduToken); !ok || stored == secretToken {
		t.Error("baidu token must be stored encrypted")
	}
	rec = doJSON(s, "PUT", "/api/v1/settings/submissions", map[string]any{
		"engines": map[string]any{"baidu_api": map[string]any{"token": baidu["credential_mask"]}},
	}, token)
	if rec.Code != 200 || s.st.EncryptedSetting(submitter.KeyBaiduToken) != secretToken {
		t.Errorf("mask should keep existing credential: code=%d", rec.Code)
	}

	// IndexNow key 格式校验。
	rec = doJSON(s, "PUT", "/api/v1/settings/submissions", map[string]any{
		"engines": map[string]any{"indexnow": map[string]any{"key": "bad key!"}},
	}, token)
	if rec.Code != 400 {
		t.Errorf("invalid indexnow key code=%d", rec.Code)
	}
}

func TestSubmissionPipelineLogsOverviewAndDedup(t *testing.T) {
	s, token := setupSubmissionServer(t)
	var mu sync.Mutex
	var received []string
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var body struct {
			URLs []string `json:"urls"`
		}
		_ = json.Unmarshal(b, &body)
		mu.Lock()
		received = append(received, body.URLs...)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer mock.Close()

	if err := s.st.SetSetting("site.url", "https://polaris.example.com"); err != nil {
		t.Fatal(err)
	}
	rec := doJSON(s, "PUT", "/api/v1/settings/submissions", map[string]any{
		"engines": map[string]any{
			"custom_webhook": map[string]any{
				"enabled": true, "endpoint": mock.URL, "method": "POST",
				"body_template": `{"urls":{{urls}}}`, "batch_mode": true,
			},
		},
	}, token)
	if rec.Code != 200 {
		t.Fatalf("configure webhook code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 连通性测试：baidu_js 不支持；未配置引擎报错；custom_webhook 成功。
	rec = doJSON(s, "POST", "/api/v1/submissions/engines/baidu_js/test", nil, token)
	if rec.Code != 400 || decodeBody(t, rec)["code"] != "test_unsupported" {
		t.Errorf("baidu_js test code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(s, "POST", "/api/v1/submissions/engines/custom_webhook/test", nil, token)
	if rec.Code != 200 || decodeBody(t, rec)["ok"] != true {
		t.Errorf("webhook test code=%d body=%s", rec.Code, rec.Body.String())
	}

	urlA := "https://polaris.example.com/blog/a"
	urlB := "https://polaris.example.com/blog/b"
	rec = doJSON(s, "POST", "/api/v1/submissions/submit", map[string]any{
		"urls": []string{urlA, urlB}, "engines": []string{"custom_webhook"}, "mode": "manual",
	}, token)
	if rec.Code != 200 {
		t.Fatalf("submit code=%d body=%s", rec.Code, rec.Body.String())
	}
	jobID := int64(decodeBody(t, rec)["job_id"].(float64))
	job := waitSubmissionJob(t, s, token, jobID)
	if job["message"] != "已完成 2/2，成功 2，失败 0" {
		t.Errorf("job message = %v", job["message"])
	}

	// 日志与概览（含 Dashboard 扩展）口径一致。
	rec = doJSON(s, "GET", "/api/v1/submissions/logs?range=7d&engine=custom_webhook&status=success", nil, token)
	if rec.Code != 200 {
		t.Fatalf("logs code=%d body=%s", rec.Code, rec.Body.String())
	}
	logs := decodeBody(t, rec)
	if int(logs["total"].(float64)) != 3 { // 1 次 test + 2 次 manual
		t.Errorf("logs total = %v", logs["total"])
	}
	rec = doJSON(s, "GET", "/api/v1/submissions/overview?range=7d", nil, token)
	if rec.Code != 200 {
		t.Fatalf("overview code=%d body=%s", rec.Code, rec.Body.String())
	}
	ov := decodeBody(t, rec)
	kpis := ov["kpis"].(map[string]any)
	if int(kpis["success"].(float64)) != 3 || int(kpis["urls_submitted"].(float64)) != 3 {
		t.Errorf("submission kpis = %v", kpis)
	}
	if len(ov["timeseries"].([]any)) != 7 {
		t.Errorf("timeseries len = %d", len(ov["timeseries"].([]any)))
	}
	rec = doJSON(s, "GET", "/api/v1/dashboard/overview?range=7d", nil, token)
	if rec.Code != 200 {
		t.Fatalf("dashboard code=%d body=%s", rec.Code, rec.Body.String())
	}
	dash := decodeBody(t, rec)["submissions"].(map[string]any)
	if int(dash["success"].(float64)) != 3 || dash["success_rate"].(float64) != 1 {
		t.Errorf("dashboard submissions = %v", dash)
	}

	// 原始 URL 无 article.updated_at，不触发去重；force 行为由文章去重测试覆盖。
	mu.Lock()
	before := len(received)
	mu.Unlock()
	rec = doJSON(s, "POST", "/api/v1/submissions/submit", map[string]any{
		"urls": []string{urlA}, "engines": []string{"custom_webhook"},
	}, token)
	if rec.Code != 200 {
		t.Fatalf("second submit code=%d", rec.Code)
	}
	waitSubmissionJob(t, s, token, int64(decodeBody(t, rec)["job_id"].(float64)))
	mu.Lock()
	after := len(received)
	mu.Unlock()
	if after != before+1 {
		t.Errorf("expected 1 additional webhook call, got %d", after-before)
	}
}

func TestAutoSubmitAndDedupOnPublish(t *testing.T) {
	s, token := setupSubmissionServer(t)
	var mu sync.Mutex
	var received []string
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var body struct {
			URLs []string `json:"urls"`
		}
		_ = json.Unmarshal(b, &body)
		mu.Lock()
		received = append(received, body.URLs...)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer mock.Close()

	if err := s.st.SetSettings(map[string]string{"site.url": "https://polaris.example.com"}); err != nil {
		t.Fatal(err)
	}
	rec := doJSON(s, "PUT", "/api/v1/settings/submissions", map[string]any{
		"engines": map[string]any{
			"custom_webhook": map[string]any{"enabled": true, "endpoint": mock.URL, "batch_mode": true},
		},
	}, token)
	if rec.Code != 200 {
		t.Fatalf("configure webhook code=%d body=%s", rec.Code, rec.Body.String())
	}

	art := &store.Article{Title: "GEO 测试文章", Slug: "geo-dedup", Status: "draft"}
	if err := s.st.CreateArticle(art); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(s, "POST", fmt.Sprintf("/api/v1/articles/%d/publish", art.ID), nil, token)
	if rec.Code != 200 {
		t.Fatalf("publish code=%d body=%s", rec.Code, rec.Body.String())
	}
	wantURL := "https://polaris.example.com/blog/geo-dedup"
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(received)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	if len(received) != 1 || received[0] != wantURL {
		t.Fatalf("auto submit received=%v want %q", received, wantURL)
	}
	mu.Unlock()

	// 去重：同一 (url, engine) 成功日志时间 >= article.updated_at 时跳过。
	saved, err := s.st.GetArticle(art.ID)
	if err != nil {
		t.Fatal(err)
	}
	skip, err := submitter.ShouldSkipByDedup(false, saved.UpdatedAt, s.st.HasRecentSuccessfulSubmission, wantURL, "custom_webhook")
	if err != nil || !skip {
		t.Fatalf("expected dedup skip: skip=%v err=%v", skip, err)
	}
	skip, err = submitter.ShouldSkipByDedup(true, saved.UpdatedAt, s.st.HasRecentSuccessfulSubmission, wantURL, "custom_webhook")
	if err != nil || skip {
		t.Fatalf("expected force to bypass dedup: skip=%v err=%v", skip, err)
	}
	rec = doJSON(s, "POST", "/api/v1/submissions/submit", map[string]any{
		"article_ids": []int64{art.ID}, "engines": []string{"custom_webhook"}, "force": false,
	}, token)
	if rec.Code != 200 {
		t.Fatalf("dedup submit code=%d body=%s", rec.Code, rec.Body.String())
	}
	job := waitSubmissionJob(t, s, token, int64(decodeBody(t, rec)["job_id"].(float64)))
	if job["message"] != "已完成 1/1，成功 0，失败 0" {
		t.Errorf("dedup job message = %v", job["message"])
	}
	mu.Lock()
	if len(received) != 1 {
		t.Errorf("dedup should not submit again, received=%v", received)
	}
	mu.Unlock()

	// force=true 忽略去重。
	rec = doJSON(s, "POST", "/api/v1/submissions/submit", map[string]any{
		"article_ids": []int64{art.ID}, "engines": []string{"custom_webhook"}, "force": true,
	}, token)
	if rec.Code != 200 {
		t.Fatalf("force submit code=%d", rec.Code)
	}
	waitSubmissionJob(t, s, token, int64(decodeBody(t, rec)["job_id"].(float64)))
	mu.Lock()
	if len(received) != 2 {
		t.Errorf("force submit should send again, received=%v", received)
	}
	mu.Unlock()
}

func TestBaiduJSInjectionOnBlogPage(t *testing.T) {
	s, token := setupSubmissionServer(t)
	if err := s.st.SetSetting("site.url", "https://polaris.example.com"); err != nil {
		t.Fatal(err)
	}
	art := &store.Article{
		Title: "自动推送测试", Slug: "baidu-push", Status: "published",
		PublishedAt: sql.NullInt64{Int64: time.Now().Unix(), Valid: true},
	}
	if err := s.st.CreateArticle(art); err != nil {
		t.Fatal(err)
	}
	rec := doJSON(s, "GET", "/blog/baidu-push", nil, "")
	if rec.Code != 200 {
		t.Fatalf("blog code=%d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "zz.bdstatic.com/linksubmit/push.js") {
		t.Error("baidu push js not injected when enabled")
	}

	rec = doJSON(s, "PUT", "/api/v1/settings/submissions", map[string]any{
		"engines": map[string]any{"baidu_js": map[string]any{"enabled": false}},
	}, token)
	if rec.Code != 200 {
		t.Fatalf("disable baidu_js code=%d", rec.Code)
	}
	rec = doJSON(s, "GET", "/blog/baidu-push", nil, "")
	if strings.Contains(rec.Body.String(), "zz.bdstatic.com/linksubmit/push.js") {
		t.Error("baidu push js should be absent when disabled")
	}
}

func TestSubmissionRobustness(t *testing.T) {
	s, token := setupSubmissionServer(t)
	rec := doJSON(s, "POST", "/api/v1/submissions/engines/custom_webhook/test", nil, token)
	if rec.Code != 400 || decodeBody(t, rec)["code"] != "site_url_required" {
		t.Errorf("site_url_required code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(s, "POST", "/api/v1/submissions/submit", map[string]any{"urls": []string{"javascript:alert(1)"}}, token)
	if rec.Code != 400 {
		t.Errorf("invalid url code=%d", rec.Code)
	}
	rec = doJSON(s, "POST", "/api/v1/submissions/submit", map[string]any{
		"urls": []string{"https://example.com/a"}, "engines": []string{"baidu_js"},
	}, token)
	if rec.Code != 400 {
		t.Errorf("baidu_js submit should be rejected, code=%d", rec.Code)
	}

	// 上游失败时记录 failed 日志，且不泄露 webhook token。
	const secret = "webhook-supersecret-token"
	failMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"rate limited ` + secret + `"}`))
	}))
	defer failMock.Close()
	if err := s.st.SetSetting("site.url", "https://polaris.example.com"); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(s, "PUT", "/api/v1/settings/submissions", map[string]any{
		"engines": map[string]any{"custom_webhook": map[string]any{
			"enabled": true, "endpoint": failMock.URL, "token": secret,
		}},
	}, token)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), secret) {
		t.Fatalf("configure failed webhook code=%d", rec.Code)
	}
	rec = doJSON(s, "POST", "/api/v1/submissions/engines/custom_webhook/test", nil, token)
	if rec.Code != 200 || decodeBody(t, rec)["ok"] != false {
		t.Fatalf("test should report ok=false: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), secret) {
		t.Errorf("secret leaked in test response: %s", rec.Body.String())
	}
	logs, _, err := s.st.ListSubmissionLogs(store.SubmissionLogQuery{Status: "failed"})
	if err != nil || len(logs) != 1 || strings.Contains(logs[0].Message+logs[0].ResponseJSON, secret) {
		t.Errorf("failed log missing or leaked secret: logs=%+v err=%v", logs, err)
	}
}
