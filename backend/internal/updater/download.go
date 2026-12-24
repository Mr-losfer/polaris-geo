package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func (u *Updater) downloadClient() *http.Client {
	if u.HTTPClient != nil {
		return u.HTTPClient
	}
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 60 * time.Second,
			IdleConnTimeout:       30 * time.Second,
		},
	}
}

const maxDownloadSize = 300 * 1024 * 1024

// downloadToFile downloads rawURL into dest. It enforces a size limit and returns bytes written.
func (u *Updater) downloadToFile(ctx context.Context, rawURL, token, dest string) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, fmt.Errorf("构造下载请求失败：%w", err)
	}
	req.Header.Set("User-Agent", "Polaris-GEO/"+fallbackVersion(u.CurrentVersion))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := u.downloadClient().Do(req)
	if err != nil {
		return 0, fmt.Errorf("下载失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return 0, fmt.Errorf("下载失败（HTTP %d）：%s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, fmt.Errorf("创建临时文件失败：%w", err)
	}
	defer f.Close()
	limited := io.LimitReader(resp.Body, maxDownloadSize+1)
	n, err := io.Copy(f, limited)
	if err != nil {
		return n, fmt.Errorf("下载中断：%w", err)
	}
	if n > maxDownloadSize {
		return n, errors.New("发布包超过大小限制")
	}
	return n, nil
}

func (u *Updater) downloadBytes(ctx context.Context, rawURL, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Polaris-GEO/"+fallbackVersion(u.CurrentVersion))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := u.downloadClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("下载失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("下载失败（HTTP %d）", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
}
