package updater

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func assetDownloadURL(a ghAsset, token string) string {
	if token != "" && a.URL != "" {
		return a.URL
	}
	if a.BrowserDownloadURL != "" {
		return a.BrowserDownloadURL
	}
	return a.URL
}

func pickBinaryAsset(assets []ghAsset, tag, goos, arch string) (*ghAsset, bool) {
	base := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(tag), "v"), "V")
	candidates := []string{
		fmt.Sprintf("polaris_%s_%s_%s.tar.gz", tag, goos, arch),
		fmt.Sprintf("polaris_%s_%s_%s.tar.gz", "v"+base, goos, arch),
		fmt.Sprintf("polaris_%s_%s_%s.tar.gz", base, goos, arch),
	}
	wanted := map[string]bool{}
	for _, c := range candidates {
		wanted[c] = true
	}
	for i := range assets {
		if wanted[assets[i].Name] {
			a := assets[i]
			return &a, true
		}
	}
	return nil, false
}

func findChecksumAsset(assets []ghAsset) *ghAsset {
	for i := range assets {
		lower := strings.ToLower(assets[i].Name)
		if lower == "checksums.txt" || lower == "sha256sums.txt" || strings.Contains(lower, "checksum") {
			a := assets[i]
			return &a
		}
	}
	return nil
}

// parseChecksums finds the sha256 hex digest for filename in sha256sum output.
func parseChecksums(text, filename string) (string, bool) {
	target := filepath.Base(filename)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(fields[0])
		if len(hash) != 64 {
			continue
		}
		if _, err := hex.DecodeString(hash); err != nil {
			continue
		}
		name := strings.TrimPrefix(strings.Join(fields[1:], " "), "*")
		if filepath.Base(name) == target || name == target {
			return hash, true
		}
	}
	return "", false
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// extractPolaris reads the tar.gz archive and extracts the "polaris" binary
// into a temp file in destDir, returning the temp path.
func extractPolaris(archivePath, destDir string) (string, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return "", fmt.Errorf("打开发布包失败：%w", err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("解压发布包失败：%w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("读取发布包失败：%w", err)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		if filepath.Base(hdr.Name) != "polaris" {
			continue
		}
		tmp, err := os.CreateTemp(destDir, ".polaris-new-*")
		if err != nil {
			return "", fmt.Errorf("创建临时可执行文件失败（目录不可写？）：%w", err)
		}
		tmpPath := tmp.Name()
		cleanup := func() {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
		if _, err := io.Copy(tmp, io.LimitReader(tr, maxDownloadSize)); err != nil {
			cleanup()
			return "", fmt.Errorf("写出新版本文件失败：%w", err)
		}
		if err := tmp.Sync(); err != nil {
			cleanup()
			return "", fmt.Errorf("同步新版本文件失败：%w", err)
		}
		if err := tmp.Chmod(0o755); err != nil {
			cleanup()
			return "", fmt.Errorf("设置可执行权限失败：%w", err)
		}
		if err := tmp.Close(); err != nil {
			_ = os.Remove(tmpPath)
			return "", fmt.Errorf("关闭新版本文件失败：%w", err)
		}
		return tmpPath, nil
	}
	return "", fmt.Errorf("发布包中未找到 polaris 可执行文件")
}
