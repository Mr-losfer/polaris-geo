package submitter

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestIndexNowPayload(t *testing.T) {
	var got struct {
		Host        string   `json:"host"`
		Key         string   `json:"key"`
		KeyLocation string   `json:"keyLocation"`
		URLList     []string `json:"urlList"`
	}
	var gotPath, gotContentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	urls := []string{"https://example.com/blog/a", "https://example.com/blog/b"}
	res, err := Submit(context.Background(), EngineIndexNow, EngineConfig{
		SiteURL:          "https://example.com",
		IndexNowKey:      "0123456789abcdef0123456789abcdef",
		IndexNowEndpoint: srv.URL,
	}, urls)
	if err != nil {
		t.Fatalf("indexnow submit failed: %v", err)
	}
	if gotPath != "/indexnow" || !strings.Contains(gotContentType, "application/json") {
		t.Errorf("path=%q content-type=%q", gotPath, gotContentType)
	}
	if got.Host != "example.com" || got.Key != "0123456789abcdef0123456789abcdef" {
		t.Errorf("payload host/key=%q/%q", got.Host, got.Key)
	}
	if got.KeyLocation != "https://example.com/indexnow.txt" {
		t.Errorf("keyLocation=%q", got.KeyLocation)
	}
	if len(got.URLList) != 2 || got.URLList[0] != urls[0] {
		t.Errorf("urlList=%v", got.URLList)
	}
	if res.HTTPStatus != 202 || res.SubmittedCount != 2 {
		t.Errorf("result=%+v", res)
	}

	// 非 200/202 视为失败，且不泄露 key。
	fail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("invalid key 0123456789abcdef0123456789abcdef"))
	}))
	defer fail.Close()
	_, err = Submit(context.Background(), EngineIndexNow, EngineConfig{
		SiteURL: "https://example.com", IndexNowKey: "0123456789abcdef0123456789abcdef",
		IndexNowEndpoint: fail.URL,
	}, urls)
	if err == nil {
		t.Fatal("expected error on HTTP 400")
	}
	if strings.Contains(err.Error(), "0123456789abcdef0123456789abcdef") {
		t.Errorf("indexnow key leaked in error: %s", err.Error())
	}
}

func TestBaiduAPIPayloadAndError(t *testing.T) {
	const token = "baidu-secret-token-999"
	var gotBody, gotCT, gotSite, gotToken, gotRawQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		gotCT = r.Header.Get("Content-Type")
		gotSite = r.URL.Query().Get("site")
		gotToken = r.URL.Query().Get("token")
		gotRawQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":2,"remain":100,"error":0,"message":"ok","not_same_site":["https://example.com/blog/b"]}`))
	}))
	defer srv.Close()

	urls := []string{"https://example.com/blog/a", "https://example.com/blog/b"}
	res, err := Submit(context.Background(), EngineBaiduAPI, EngineConfig{
		SiteURL: "https://example.com/", BaiduToken: token, BaiduEndpoint: srv.URL,
	}, urls)
	if err != nil {
		t.Fatalf("baidu submit failed: %v", err)
	}
	if gotSite != "https://example.com" || gotToken != token {
		t.Errorf("query site/token=%q/%q", gotSite, gotToken)
	}
	// Baidu rejects URL-encoded site values, so the raw query must keep it literal.
	if !strings.Contains(gotRawQuery, "site=https://example.com") || strings.Contains(gotRawQuery, "%3A") {
		t.Errorf("raw query must keep site unescaped, got %q", gotRawQuery)
	}
	if gotCT != "text/plain; charset=utf-8" || gotBody != strings.Join(urls, "\n") {
		t.Errorf("ct=%q body=%q", gotCT, gotBody)
	}
	if res.SubmittedCount != 2 || res.Rejected["https://example.com/blog/b"] != "not_same_site" {
		t.Errorf("result=%+v", res)
	}

	fail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"error":40100,"message":"token 无效 ` + token + `"}`))
	}))
	defer fail.Close()
	_, err = Submit(context.Background(), EngineBaiduAPI, EngineConfig{
		SiteURL: "https://example.com", BaiduToken: token, BaiduEndpoint: fail.URL,
	}, urls)
	if err == nil || !strings.Contains(err.Error(), "未接收") {
		t.Fatalf("expected baidu error, got %v", err)
	}
	if strings.Contains(err.Error(), token) {
		t.Errorf("baidu token leaked: %s", err.Error())
	}
}

func TestBingAPIBatchAndErrors(t *testing.T) {
	const apiKey = "bing-key-abcdef"
	var gotSiteURL string
	var gotURLList []string
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.URL.Query().Get("apikey")
		var body struct {
			SiteURL string   `json:"siteUrl"`
			URLList []string `json:"urlList"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotSiteURL = body.SiteURL
		gotURLList = body.URLList
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"d":null}`))
	}))
	defer srv.Close()

	urls := []string{"https://example.com/blog/a"}
	res, err := Submit(context.Background(), EngineBingAPI, EngineConfig{
		SiteURL: "https://example.com", BingAPIKey: apiKey, BingEndpoint: srv.URL,
	}, urls)
	if err != nil {
		t.Fatalf("bing submit failed: %v", err)
	}
	if gotKey != apiKey || gotSiteURL != "https://example.com" || len(gotURLList) != 1 {
		t.Errorf("bing payload key=%q siteUrl=%q list=%v", gotKey, gotSiteURL, gotURLList)
	}
	if res.SubmittedCount != 1 || res.HTTPStatus != 200 {
		t.Errorf("result=%+v", res)
	}

	for _, code := range []int{401, 403, 429} {
		status := code
		bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"forbidden ` + apiKey + `"}`))
		}))
		_, err := Submit(context.Background(), EngineBingAPI, EngineConfig{
			SiteURL: "https://example.com", BingAPIKey: apiKey, BingEndpoint: bad.URL,
		}, urls)
		bad.Close()
		if err == nil || strings.Contains(err.Error(), apiKey) {
			t.Errorf("status %d: err=%v", status, err)
		}
		if status == 429 && !strings.Contains(err.Error(), "429") {
			t.Errorf("429 error should be readable: %v", err)
		}
	}
}

func TestBaiduAPIAuthDiagnostics(t *testing.T) {
	const token = "baidu-secret-token-999"
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":401,"message":"site error","token":"` + token + `"}`))
	}))
	defer bad.Close()

	_, err := Submit(context.Background(), EngineBaiduAPI, EngineConfig{
		SiteURL: "https://example.com", BaiduToken: token, BaiduEndpoint: bad.URL,
	}, []string{"https://example.com/blog/a"})
	if err == nil {
		t.Fatal("expected baidu auth error")
	}
	const guide = "百度 token 与站点不匹配：请确认该 token 属于已验证站点，且「站点与品牌」中的站点 URL 与百度搜索资源平台验证的站点一致。"
	if !strings.Contains(err.Error(), guide) {
		t.Errorf("baidu 401 diagnostic missing: %v", err)
	}
	if strings.Contains(err.Error(), token) {
		t.Errorf("baidu token leaked: %v", err)
	}
}

func TestBingAPIAuthDiagnostics(t *testing.T) {
	const apiKey = "bing-key-abcdef"
	const guide = "Bing Webmaster API Key 无效或无权限：请在 Bing Webmaster Tools → Settings → API access 重新生成 API key，并确认站点已验证；也可改用免配置的 IndexNow。"
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "401", status: http.StatusUnauthorized, body: `{"error":"unauthorized ` + apiKey + `"}`},
		{name: "403", status: http.StatusForbidden, body: `{"error":"forbidden ` + apiKey + `"}`},
		{name: "NotAuthorized", status: http.StatusBadRequest, body: `{"Message":"NotAuthorized ` + apiKey + `"}`},
		{name: "ErrorCode14", status: http.StatusOK, body: `{"ErrorCode":14,"Message":"InvalidApiKey ` + apiKey + `"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer bad.Close()
			_, err := Submit(context.Background(), EngineBingAPI, EngineConfig{
				SiteURL: "https://example.com", BingAPIKey: apiKey, BingEndpoint: bad.URL,
			}, []string{"https://example.com/blog/a"})
			if err == nil {
				t.Fatal("expected bing auth error")
			}
			if !strings.Contains(err.Error(), guide) {
				t.Errorf("bing diagnostic missing: %v", err)
			}
			if strings.Contains(err.Error(), apiKey) {
				t.Errorf("bing api key leaked: %v", err)
			}
		})
	}
}

func TestGoogleIndexingJWTAndPublish(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privPEM := pemEncodeRSAKey(t, priv)
	const accessToken = "ya29.google-access-token-secret"
	const clientEmail = "polaris@test-123.iam.gserviceaccount.com"

	var tokenAssertion string
	var publishAuth, publishBody, publishCT string
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		vals, _ := url.ParseQuery(string(b))
		tokenAssertion = vals.Get("assertion")
		if vals.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
			t.Errorf("unexpected grant_type=%q", vals.Get("grant_type"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"` + accessToken + `"}`))
	}))
	defer tokenSrv.Close()

	pubSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		publishAuth = r.Header.Get("Authorization")
		publishCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		publishBody = string(b)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"urlNotificationMetadata":{}}`))
	}))
	defer pubSrv.Close()

	saJSON, _ := json.Marshal(map[string]string{
		"client_email": clientEmail,
		"private_key":  privPEM,
		"token_uri":    tokenSrv.URL,
	})
	res, err := Submit(context.Background(), EngineGoogleIndexing, EngineConfig{
		GoogleServiceAccount: string(saJSON),
		GoogleTokenURI:       tokenSrv.URL,
		GooglePublishURL:     pubSrv.URL,
	}, []string{"https://example.com/blog/a"})
	if err != nil {
		t.Fatalf("google submit failed: %v", err)
	}
	if res.SubmittedCount != 1 || res.HTTPStatus != 200 {
		t.Errorf("result=%+v", res)
	}
	if strings.Contains(res.Message+res.ResponseJSON, accessToken) || strings.Contains(res.ResponseJSON, "PRIVATE KEY") {
		t.Errorf("google secret leaked: %+v", res)
	}

	parts := strings.Split(tokenAssertion, ".")
	if len(parts) != 3 {
		t.Fatalf("jwt parts = %d", len(parts))
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	_ = json.Unmarshal(headerJSON, &header)
	if header.Alg != "RS256" || header.Typ != "JWT" {
		t.Errorf("jwt header=%+v", header)
	}
	claimsJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims struct {
		Iss   string `json:"iss"`
		Scope string `json:"scope"`
		Aud   string `json:"aud"`
		Iat   int64  `json:"iat"`
		Exp   int64  `json:"exp"`
	}
	_ = json.Unmarshal(claimsJSON, &claims)
	if claims.Iss != clientEmail || claims.Scope != GoogleIndexingScope || claims.Aud != tokenSrv.URL || claims.Exp <= claims.Iat {
		t.Errorf("jwt claims=%+v", claims)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&priv.PublicKey, crypto.SHA256, digest[:], sig); err != nil {
		t.Errorf("jwt RS256 signature invalid: %v", err)
	}

	if publishAuth != "Bearer "+accessToken || !strings.Contains(publishCT, "application/json") {
		t.Errorf("publish auth=%q ct=%q", publishAuth, publishCT)
	}
	var pubBody struct {
		URL  string `json:"url"`
		Type string `json:"type"`
	}
	_ = json.Unmarshal([]byte(publishBody), &pubBody)
	if pubBody.URL != "https://example.com/blog/a" || pubBody.Type != "URL_UPDATED" {
		t.Errorf("publish body=%+v", pubBody)
	}

	// 上游发布失败时应报错，且不泄露 access_token 与私钥。
	badPub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"forbidden ` + accessToken + `"}`))
	}))
	defer badPub.Close()
	_, err = Submit(context.Background(), EngineGoogleIndexing, EngineConfig{
		GoogleServiceAccount: string(saJSON),
		GoogleTokenURI:       tokenSrv.URL,
		GooglePublishURL:     badPub.URL,
	}, []string{"https://example.com/blog/a"})
	if err == nil || strings.Contains(err.Error(), accessToken) || strings.Contains(err.Error(), "PRIVATE KEY") {
		t.Errorf("expected redacted google error, got %v", err)
	}
}

func pemEncodeRSAKey(t *testing.T, priv *rsa.PrivateKey) string {
	t.Helper()
	der := x509.MarshalPKCS1PrivateKey(priv)
	return "-----BEGIN RSA PRIVATE KEY-----\n" + base64.StdEncoding.EncodeToString(der) + "\n-----END RSA PRIVATE KEY-----"
}

func TestSo360Submit(t *testing.T) {
	const token = "so360-secret-token"
	var gotSite, gotToken, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSite = r.URL.Query().Get("site")
		gotToken = r.URL.Query().Get("token")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":1}`))
	}))
	defer srv.Close()
	res, err := Submit(context.Background(), EngineSo360, EngineConfig{
		SiteURL: "https://example.com", So360Token: token, So360Endpoint: srv.URL,
	}, []string{"https://example.com/blog/a"})
	if err != nil {
		t.Fatalf("so360 submit failed: %v", err)
	}
	if gotSite != "example.com" || gotToken != token || gotBody != "https://example.com/blog/a" {
		t.Errorf("so360 payload site=%q token=%q body=%q", gotSite, gotToken, gotBody)
	}
	if res.HTTPStatus != 200 || res.SubmittedCount != 1 {
		t.Errorf("result=%+v", res)
	}
}

func TestCustomWebhookTemplateAndModes(t *testing.T) {
	const token = "webhook-secret-token"
	type captured struct {
		Method, Auth, Custom, Body string
	}
	var seen []captured
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		seen = append(seen, captured{
			Method: r.Method, Auth: r.Header.Get("Authorization"),
			Custom: r.Header.Get("X-Polaris-Site"), Body: string(b),
		})
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"token":"` + token + `"}`))
	}))
	defer srv.Close()

	cfg := EngineConfig{
		SiteURL:             "https://example.com",
		WebhookEndpoint:     srv.URL,
		WebhookMethod:       "PUT",
		WebhookHeaders:      `{"X-Polaris-Site":"{{site_url}}"}`,
		WebhookBodyTemplate: `{"urls":{{urls}},"single":{{url}},"site":"{{site_url}}","token":"{{token}}"}`,
		WebhookToken:        token,
		WebhookBatchMode:    true,
	}
	res, err := Submit(context.Background(), EngineCustomWebhook, cfg, []string{"https://example.com/blog/a"})
	if err != nil {
		t.Fatalf("webhook submit failed: %v", err)
	}
	if len(seen) != 1 || seen[0].Method != "PUT" || seen[0].Auth != "Bearer "+token || seen[0].Custom != "https://example.com" {
		t.Fatalf("captured=%+v", seen)
	}
	want := `{"urls":["https://example.com/blog/a"],"single":"https://example.com/blog/a","site":"https://example.com","token":"` + token + `"}`
	if seen[0].Body != want {
		t.Errorf("body=%q want=%q", seen[0].Body, want)
	}
	if strings.Contains(res.Message+res.ResponseJSON, token) {
		t.Errorf("webhook token leaked: %+v", res)
	}

	// batch_mode=false：逐条发送，{{url}} 在每条中生效。
	seen = nil
	cfg.WebhookBatchMode = false
	cfg.WebhookBodyTemplate = `{"url":{{url}}}`
	res, err = Submit(context.Background(), EngineCustomWebhook, cfg,
		[]string{"https://example.com/blog/a", "https://example.com/blog/b"})
	if err != nil {
		t.Fatalf("webhook single-mode submit failed: %v", err)
	}
	if len(seen) != 2 || seen[0].Body != `{"url":"https://example.com/blog/a"}` || seen[1].Body != `{"url":"https://example.com/blog/b"}` {
		t.Errorf("single mode seen=%+v", seen)
	}
	if res.SubmittedCount != 2 {
		t.Errorf("result=%+v", res)
	}
}

func TestShouldSkipByDedupAndCatalog(t *testing.T) {
	hasRecent := func(url, engine string, since int64) (bool, error) {
		return url == "https://example.com/blog/a" && engine == EngineIndexNow && since == 100, nil
	}
	skip, err := ShouldSkipByDedup(false, 100, hasRecent, "https://example.com/blog/a", EngineIndexNow)
	if err != nil || !skip {
		t.Errorf("expected skip, got skip=%v err=%v", skip, err)
	}
	skip, err = ShouldSkipByDedup(false, 100, hasRecent, "https://example.com/blog/b", EngineIndexNow)
	if err != nil || skip {
		t.Errorf("expected no skip, got skip=%v err=%v", skip, err)
	}
	skip, err = ShouldSkipByDedup(true, 100, hasRecent, "https://example.com/blog/a", EngineIndexNow)
	if err != nil || skip {
		t.Errorf("force should bypass dedup, got skip=%v err=%v", skip, err)
	}
	skip, err = ShouldSkipByDedup(false, 100, func(string, string, int64) (bool, error) {
		return false, errors.New("db err")
	}, "https://example.com/blog/a", EngineIndexNow)
	if err == nil || skip {
		t.Errorf("db error should propagate, got skip=%v err=%v", skip, err)
	}

	cat := Catalog()
	if len(cat) != 7 {
		t.Fatalf("catalog len=%d", len(cat))
	}
	if SupportsServerSubmit(EngineBaiduJS) || Get(EngineBaiduJS) != nil {
		t.Error("baidu_js must not be server-submittable")
	}
	if BatchLimit(EngineIndexNow, true) != 10000 || BatchLimit(EngineBaiduAPI, true) != 2000 ||
		BatchLimit(EngineBingAPI, true) != 500 || BatchLimit(EngineGoogleIndexing, true) != 1 {
		t.Error("unexpected batch limits")
	}
	if !IsConfigured(EngineIndexNow, EngineConfig{IndexNowKey: "abc"}) || IsConfigured(EngineBaiduAPI, EngineConfig{}) {
		t.Error("configured detection failed")
	}
}

func TestSanitizeText(t *testing.T) {
	cfg := EngineConfig{BaiduToken: "tok en+1"}
	in := "fail with tok+en%2B1 and tok en+1"
	out := sanitizeText(in, cfg, 300)
	if strings.Contains(out, "tok+en%2B1") || strings.Contains(out, "tok en+1") {
		t.Errorf("secret leaked: %q", out)
	}
}

func TestNormalizeBaiduEndpoint(t *testing.T) {
	cases := map[string]string{
		"https://data.zz.baidu.com/urls":      "http://data.zz.baidu.com/urls",
		"https://data.zz.baidu.com/urls?x=1":  "http://data.zz.baidu.com/urls?x=1",
		"http://data.zz.baidu.com/urls":       "http://data.zz.baidu.com/urls",
		"https://example.com/baidu-submit":    "https://example.com/baidu-submit",
		"https://evil-zz.baidu.com.example/x": "https://evil-zz.baidu.com.example/x",
	}
	for in, want := range cases {
		if got := normalizeBaiduEndpoint(in); got != want {
			t.Errorf("normalizeBaiduEndpoint(%q) = %q, want %q", in, got, want)
		}
	}
	if DefaultBaiduEndpoint != "http://data.zz.baidu.com/urls" {
		t.Errorf("DefaultBaiduEndpoint = %q, want http scheme", DefaultBaiduEndpoint)
	}
}

func TestBaiduRejectsUnsafeSiteAndToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("server must not be called for invalid input")
		_, _ = w.Write([]byte(`{"success":1}`))
	}))
	defer srv.Close()
	if _, err := Submit(context.Background(), EngineBaiduAPI, EngineConfig{
		SiteURL: "https://example.com/?x=1", BaiduToken: "abc123", BaiduEndpoint: srv.URL,
	}, []string{"https://example.com/a"}); err == nil {
		t.Error("expected error for site URL containing query chars")
	}
	if _, err := Submit(context.Background(), EngineBaiduAPI, EngineConfig{
		SiteURL: "https://example.com", BaiduToken: "bad token&x=1", BaiduEndpoint: srv.URL,
	}, []string{"https://example.com/a"}); err == nil {
		t.Error("expected error for token with unsafe chars")
	}
}
