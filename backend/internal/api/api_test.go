package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/config"
	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := st.EnsureSecret("test-secret"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load("v0.1.0", "abc", "2026-01-01T00:00:00Z")
	cfg.Secret = "test-secret"
	cfg.CORSOrigins = []string{"https://app.example.com"}
	return New(Deps{
		Store: st, Cfg: cfg,
		Version: cfg.Version, Commit: cfg.Commit, BuildTime: cfg.BuildTime,
		StartTime: time.Now(), BaseCtx: context.Background(),
	})
}

func doJSON(s *Server, method, path string, body any, token string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("invalid json body: %v (%s)", err, rec.Body.String())
	}
	return out
}

func TestAuthSetupLoginAndStatus(t *testing.T) {
	s := newTestServer(t)

	rec := doJSON(s, "GET", "/api/v1/system/status", nil, "")
	if rec.Code != 200 {
		t.Fatalf("status code = %d", rec.Code)
	}
	st := decodeBody(t, rec)
	if st["initialized"] != false || st["version"] != "v0.1.0" {
		t.Errorf("status = %v", st)
	}

	rec = doJSON(s, "GET", "/api/v1/articles", nil, "")
	if rec.Code != 401 {
		t.Errorf("unauthorized code = %d", rec.Code)
	}

	rec = doJSON(s, "POST", "/api/v1/auth/setup", map[string]string{"username": "admin", "password": "secret123"}, "")
	if rec.Code != 200 {
		t.Fatalf("setup code = %d body=%s", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	token, _ := body["token"].(string)
	if token == "" {
		t.Fatal("missing token")
	}
	rec = doJSON(s, "POST", "/api/v1/auth/setup", map[string]string{"username": "x", "password": "secret123"}, "")
	if rec.Code != 409 {
		t.Errorf("second setup code = %d", rec.Code)
	}
	rec = doJSON(s, "POST", "/api/v1/auth/login", map[string]string{"username": "admin", "password": "wrong"}, "")
	if rec.Code != 401 {
		t.Errorf("wrong login code = %d", rec.Code)
	}
	rec = doJSON(s, "GET", "/api/v1/auth/me", nil, token)
	if rec.Code != 200 || decodeBody(t, rec)["username"] != "admin" {
		t.Errorf("me failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(s, "GET", "/api/v1/auth/me", nil, "bad.token")
	if rec.Code != 401 {
		t.Errorf("bad token code = %d", rec.Code)
	}

	rec = doJSON(s, "PUT", "/api/v1/settings/ai", map[string]any{"api_key": "sk-test-1234567890", "base_url": "https://api.example.com"}, token)
	if rec.Code != 200 {
		t.Fatalf("put ai settings code = %d", rec.Code)
	}
	ai := decodeBody(t, rec)
	if ai["has_key"] != true || ai["api_key"] != "sk-…7890" || ai["base_url"] != "https://api.example.com/v1" {
		t.Errorf("masked ai settings = %v", ai)
	}
	if strings.Contains(rec.Body.String(), "1234567890") && !strings.Contains(rec.Body.String(), "…7890") {
		t.Errorf("plain api key leaked")
	}
}

func TestPublicTrackingAndPages(t *testing.T) {
	s := newTestServer(t)

	rec := doJSON(s, "GET", "/t.js", nil, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "window.Polaris") {
		t.Errorf("t.js failed: %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Errorf("t.js content-type = %q", ct)
	}

	rec = doJSON(s, "GET", "/api/v1/track/px.gif", nil, "")
	if rec.Code != 200 || rec.Body.Len() != 43 || rec.Header().Get("Content-Type") != "image/gif" {
		t.Errorf("px.gif code=%d len=%d", rec.Code, rec.Body.Len())
	}

	rec = doJSON(s, "POST", "/api/v1/track", nil, "")
	req := httptest.NewRequest("POST", "/api/v1/track", strings.NewReader("{bad json"))
	req.Header.Set("User-Agent", "Mozilla/5.0 Chrome/120")
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 204 {
		t.Errorf("track bad json code = %d", rec.Code)
	}

	req = httptest.NewRequest("GET", "/blog/missing", nil)
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "noindex") {
		t.Errorf("blog missing code=%d", rec.Code)
	}
	req = httptest.NewRequest("GET", "/go/missing", nil)
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Errorf("go missing code=%d", rec.Code)
	}
	req = httptest.NewRequest("GET", "/api/v1/nope", nil)
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 404 || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Errorf("api 404 code=%d ct=%s", rec.Code, rec.Header().Get("Content-Type"))
	}
}
