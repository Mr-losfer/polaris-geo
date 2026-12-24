package updater

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.1.0", "v0.1.0", 0},
		{"0.1.0", "v0.1.0", 0},
		{"v0.1.0", "v0.1.1", -1},
		{"v0.2.0", "v0.1.9", 1},
		{"v1.0.0", "v0.99.99", 1},
		{"v0.2.0-rc.1", "v0.2.0", -1},
		{"v0.2.0", "v0.2.0-rc.1", 1},
		{"v0.2.0-rc.1", "v0.2.0-rc.2", -1},
		{"v0.2.0-rc.10", "v0.2.0-rc.2", 1},
		{"dev", "v0.1.0", -1},
		{"v0.0.1", "dev", 1},
		{"v1.2.3+build", "1.2.3", 0},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestPickBinaryAsset(t *testing.T) {
	assets := []ghAsset{
		{Name: "checksums.txt"},
		{Name: "polaris_v0.2.1_linux_amd64.tar.gz"},
		{Name: "polaris_v0.2.1_linux_arm64.tar.gz"},
	}
	if a, ok := pickBinaryAsset(assets, "v0.2.1", "linux", "amd64"); !ok || a.Name != "polaris_v0.2.1_linux_amd64.tar.gz" {
		t.Errorf("amd64 asset = %+v ok=%v", a, ok)
	}
	if a, ok := pickBinaryAsset(assets, "0.2.1", "linux", "arm64"); !ok || a.Name != "polaris_v0.2.1_linux_arm64.tar.gz" {
		t.Errorf("arm64 asset without v = %+v ok=%v", a, ok)
	}
	if _, ok := pickBinaryAsset(assets, "v9.9.9", "linux", "amd64"); ok {
		t.Errorf("unexpected match for missing version")
	}
	if cs := findChecksumAsset(assets); cs == nil || cs.Name != "checksums.txt" {
		t.Errorf("checksum asset = %+v", cs)
	}
}

func TestParseChecksums(t *testing.T) {
	hash := strings.Repeat("a", 64)
	text := "# comment\n" + hash + "  polaris_v0.2.1_linux_amd64.tar.gz\n" + strings.Repeat("b", 64) + " *other.tar.gz\n"
	got, ok := parseChecksums(text, "polaris_v0.2.1_linux_amd64.tar.gz")
	if !ok || got != hash {
		t.Errorf("parse = %q ok=%v", got, ok)
	}
	if _, ok := parseChecksums(text, "missing.tar.gz"); ok {
		t.Errorf("missing file should not match")
	}
	if _, ok := parseChecksums("badline\n", "a"); ok {
		t.Errorf("bad line should not match")
	}
}

func TestCheckWithMockGitHub(t *testing.T) {
	var gotPath, gotAuth, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name":"v0.2.0","body":"release notes","html_url":"https://github.com/acme/demo/releases/tag/v0.2.0",
			"published_at":"2026-01-02T03:04:05Z",
			"assets":[{"name":"polaris_v0.2.0_linux_amd64.tar.gz","size":123,"browser_download_url":"https://example.com/a.tar.gz"}]
		}`))
	}))
	defer srv.Close()
	t.Setenv("POLARIS_GITHUB_API", srv.URL)

	u := &Updater{CurrentVersion: "v0.1.0", ModeOverride: "docker", SocketPath: "/nonexistent"}
	// fill store settings using an in-memory store
	st := newTestStore(t)
	u.Store = st
	_ = st.SetSetting("update.repo", "acme/demo")
	if err := st.SetEncryptedSetting("update.token", "tok-123"); err != nil {
		t.Fatal(err)
	}

	res := u.Check(context.Background())
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if gotPath != "/repos/acme/demo/releases/latest" {
		t.Errorf("path = %q", gotPath)
	}
	if gotAuth != "Bearer tok-123" {
		t.Errorf("auth = %q", gotAuth)
	}
	if !strings.HasPrefix(gotUA, "Polaris-GEO/") {
		t.Errorf("ua = %q", gotUA)
	}
	if res.LatestVersion != "v0.2.0" || !res.HasUpdate {
		t.Errorf("latest=%q has_update=%v", res.LatestVersion, res.HasUpdate)
	}
	if res.ReleaseNotes != "release notes" || res.ReleaseURL == "" || res.PublishedAt != "2026-01-02T03:04:05Z" {
		t.Errorf("release fields = %+v", res)
	}
	if len(res.Assets) != 1 || res.Assets[0].Name != "polaris_v0.2.0_linux_amd64.tar.gz" || res.Assets[0].Size != 123 {
		t.Errorf("assets = %+v", res.Assets)
	}
	if !res.CanAutoUpdate || res.UpdateMode != "docker" {
		t.Errorf("mode fields = auto:%v mode:%q", res.CanAutoUpdate, res.UpdateMode)
	}

	u.CurrentVersion = "v0.2.0"
	res2 := u.Check(context.Background())
	if res2.HasUpdate {
		t.Errorf("same version should not have update")
	}
	u.CurrentVersion = "v0.3.0"
	if u.Check(context.Background()).HasUpdate {
		t.Errorf("newer current should not have update")
	}
}

func TestCheckGitHubErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	}))
	defer srv.Close()
	t.Setenv("POLARIS_GITHUB_API", srv.URL)
	u := &Updater{CurrentVersion: "v0.1.0", ModeOverride: "manual"}
	res := u.Check(context.Background())
	if res.Error == "" || !strings.Contains(res.Error, "Release") {
		t.Errorf("expected release error, got %q", res.Error)
	}
	if res.HasUpdate || res.CanAutoUpdate {
		t.Errorf("unexpected flags: %+v", res)
	}
	srv.Close()
	res2 := u.Check(context.Background())
	if res2.Error == "" {
		t.Errorf("expected network error when server closed")
	}
}
