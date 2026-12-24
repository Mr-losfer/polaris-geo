package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

const defaultRepo = "Mr-losfer/polaris-geo"

// ReleaseAsset describes a downloadable release asset.
type ReleaseAsset struct {
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	DownloadURL string `json:"download_url"`
}

// CheckResult is the response of GET /system/updates/check.
type CheckResult struct {
	CurrentVersion string         `json:"current_version"`
	LatestVersion  string         `json:"latest_version"`
	HasUpdate      bool           `json:"has_update"`
	ReleaseNotes   string         `json:"release_notes"`
	ReleaseURL     string         `json:"release_url"`
	PublishedAt    string         `json:"published_at"`
	Assets         []ReleaseAsset `json:"assets"`
	CanAutoUpdate  bool           `json:"can_auto_update"`
	UpdateMode     string         `json:"update_mode"`
	CheckedAt      string         `json:"checked_at"`
	Error          string         `json:"error,omitempty"`
}

// Updater implements GitHub release checks and self-update.
type Updater struct {
	Store          *store.Store
	CurrentVersion string
	SocketPath     string
	ExePath        string
	ModeOverride   string
	HTTPClient     *http.Client
}

// New creates an Updater.
func New(st *store.Store, currentVersion string) *Updater {
	return &Updater{Store: st, CurrentVersion: currentVersion}
}

func githubAPIBase() string {
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("POLARIS_GITHUB_API")), "/"); v != "" {
		return v
	}
	return "https://api.github.com"
}

func (u *Updater) repo() string {
	if u.Store != nil {
		if r := strings.TrimSpace(u.Store.StringSetting("update.repo", "")); r != "" {
			return r
		}
	}
	return defaultRepo
}

// Repo returns the configured update repository (owner/name).
func (u *Updater) Repo() string { return u.repo() }

func (u *Updater) token() string {
	if u.Store == nil {
		return ""
	}
	return u.Store.EncryptedSetting("update.token")
}

func (u *Updater) apiClient() *http.Client {
	if u.HTTPClient != nil {
		return u.HTTPClient
	}
	return &http.Client{Timeout: 20 * time.Second}
}

func (u *Updater) socketPath() string {
	if strings.TrimSpace(u.SocketPath) != "" {
		return u.SocketPath
	}
	return "/var/run/docker.sock"
}

func (u *Updater) executablePath() string {
	if strings.TrimSpace(u.ExePath) != "" {
		return u.ExePath
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved
	}
	return exe
}

func socketReachable(path string) bool {
	conn, err := net.DialTimeout("unix", path, 700*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// DetectMode returns docker, binary or manual.
func (u *Updater) DetectMode() string {
	if m := strings.TrimSpace(u.ModeOverride); m != "" {
		return m
	}
	_, dockerErr := os.Stat("/.dockerenv")
	inDocker := dockerErr == nil
	socketOK := socketReachable(u.socketPath())
	if inDocker && socketOK {
		return "docker"
	}
	if !inDocker && executableWritable(u.executablePath()) {
		return "binary"
	}
	return "manual"
}

func executableWritable(exe string) bool {
	if exe == "" {
		return false
	}
	// On Linux a running binary cannot be opened for writing (ETXTBSY), but it can
	// be atomically replaced by renaming a new file over it when the directory is
	// writable. Check that the file exists and its directory accepts temp files.
	fi, err := os.Stat(exe)
	if err != nil || fi.IsDir() {
		return false
	}
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".polaris-wtest-*")
	if err != nil {
		return false
	}
	name := tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(name)
	return true
}

// CanAutoUpdate reports whether automatic update is supported in this environment.
func (u *Updater) CanAutoUpdate() bool { return u.DetectMode() != "manual" }

// HTTPClient for API/release queries.

type ghAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
	URL                string `json:"url"`
}

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	PublishedAt string    `json:"published_at"`
	Message     string    `json:"message"`
	Assets      []ghAsset `json:"assets"`
}

func (u *Updater) fetchRelease(ctx context.Context, repo, token, tag string) (*ghRelease, error) {
	tag = strings.TrimSpace(tag)
	path := "/repos/" + repo + "/releases/latest"
	if tag != "" && tag != "latest" {
		path = "/repos/" + repo + "/releases/tags/" + url.PathEscape(tag)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubAPIBase()+path, nil)
	if err != nil {
		return nil, fmt.Errorf("构造 GitHub 请求失败：%w", err)
	}
	req.Header.Set("User-Agent", "Polaris-GEO/"+fallbackVersion(u.CurrentVersion))
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := u.apiClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 GitHub 失败：%w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if resp.StatusCode == http.StatusNotFound {
		if tag != "" && tag != "latest" {
			// Fallback: try with a leading "v" (tags are usually vX.Y.Z).
			if !strings.HasPrefix(tag, "v") {
				if rel, rerr := u.fetchRelease(ctx, repo, token, "v"+tag); rerr == nil {
					return rel, nil
				}
			}
			return nil, fmt.Errorf("未找到版本 %s 对应的 Release", tag)
		}
		return nil, fmt.Errorf("仓库 %s 尚未发布任何 Release", repo)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var gh ghRelease
		_ = json.Unmarshal(body, &gh)
		msg := strings.TrimSpace(gh.Message)
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("GitHub API 拒绝访问（HTTP %d）：%s，请检查仓库是否公开或 Token 是否有效", resp.StatusCode, msg)
		}
		return nil, fmt.Errorf("GitHub API 返回错误（HTTP %d）：%s", resp.StatusCode, msg)
	}
	var rel ghRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return nil, fmt.Errorf("解析 Release 数据失败：%w", err)
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return nil, fmt.Errorf("Release 数据缺少版本标签")
	}
	return &rel, nil
}

func fallbackVersion(v string) string {
	if strings.TrimSpace(v) == "" {
		return "dev"
	}
	return strings.TrimSpace(v)
}

// Check queries GitHub for the latest release and compares versions.
// It never returns an HTTP-level error; failures are reported in Result.Error.
func (u *Updater) Check(ctx context.Context) CheckResult {
	mode := u.DetectMode()
	res := CheckResult{
		CurrentVersion: fallbackVersion(u.CurrentVersion),
		Assets:         []ReleaseAsset{},
		CanAutoUpdate:  mode != "manual",
		UpdateMode:     mode,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
	}
	rel, err := u.fetchRelease(ctx, u.repo(), u.token(), "")
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.LatestVersion = rel.TagName
	res.HasUpdate = CompareVersions(u.CurrentVersion, rel.TagName) < 0
	res.ReleaseNotes = rel.Body
	res.ReleaseURL = rel.HTMLURL
	res.PublishedAt = rel.PublishedAt
	if res.PublishedAt != "" {
		if t, err := time.Parse(time.RFC3339, res.PublishedAt); err == nil {
			res.PublishedAt = t.UTC().Format(time.RFC3339)
		}
	}
	for _, a := range rel.Assets {
		res.Assets = append(res.Assets, ReleaseAsset{Name: a.Name, Size: a.Size, DownloadURL: a.BrowserDownloadURL})
	}
	return res
}
