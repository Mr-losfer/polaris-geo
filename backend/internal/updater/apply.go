package updater

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

// ErrUnsupported is returned when the environment cannot auto-update.
var ErrUnsupported = errors.New("当前运行环境不支持自动更新，请手动更新")

// ApplyOptions configures an update run.
type ApplyOptions struct {
	JobID     int64
	HistoryID int64
	Version   string
	Mode      string
}

// Apply dispatches to the docker or binary update implementation.
func (u *Updater) Apply(ctx context.Context, opts ApplyOptions) error {
	mode := u.DetectMode()
	if strings.TrimSpace(opts.Mode) != "" {
		mode = opts.Mode
	}
	switch mode {
	case "docker":
		return u.applyDocker(ctx, opts)
	case "binary":
		return u.applyBinary(ctx, opts)
	default:
		return ErrUnsupported
	}
}

func (u *Updater) finishUpdate(jobID, historyID int64, status, msg string) {
	if u.Store == nil {
		return
	}
	if jobID > 0 {
		jobStatus := "failed"
		if status == "done" {
			jobStatus = "done"
		}
		_ = u.Store.FinishJob(jobID, jobStatus, msg)
	}
	if historyID > 0 {
		_ = u.Store.UpdateHistoryStatus(historyID, status, msg)
	}
}

func (u *Updater) progress(jobID int64, pct int, msg string) {
	if u.Store == nil || jobID <= 0 {
		return
	}
	_ = u.Store.UpdateJob(jobID, "running", pct, msg)
}

func (u *Updater) applyBinary(ctx context.Context, opts ApplyOptions) error {
	fail := func(msg string) error {
		msg = "二进制更新失败：" + msg
		u.finishUpdate(opts.JobID, opts.HistoryID, "failed", msg)
		return errors.New(msg)
	}
	exe := u.executablePath()
	if !executableWritable(exe) {
		return fail("当前可执行文件或所在目录不可写")
	}
	repo, token := u.repo(), u.token()
	tag := strings.TrimSpace(opts.Version)
	u.progress(opts.JobID, 10, "正在获取发布信息…")
	rel, err := u.fetchRelease(ctx, repo, token, tag)
	if err != nil {
		return fail(err.Error())
	}
	if tag == "" || tag == "latest" {
		tag = rel.TagName
	}
	arch := runtime.GOARCH
	if arch != "amd64" && arch != "arm64" {
		return fail("不支持的 CPU 架构：" + arch)
	}
	asset, ok := pickBinaryAsset(rel.Assets, tag, "linux", arch)
	if !ok {
		return fail(fmt.Sprintf("未找到适用于 linux/%s 的发布包（polaris_%s_linux_%s.tar.gz）", arch, tag, arch))
	}

	dbDir := os.TempDir()
	if u.Store != nil {
		p := u.Store.Path()
		if p != "" && p != ":memory:" && !strings.HasPrefix(p, "file:") {
			dbDir = filepath.Dir(p)
		}
	}
	updatesDir := filepath.Join(dbDir, "updates")
	if err := os.MkdirAll(updatesDir, 0o755); err != nil {
		return fail("创建更新目录失败：" + err.Error())
	}
	archivePath := filepath.Join(updatesDir, asset.Name+".tmp")
	defer os.Remove(archivePath)

	u.progress(opts.JobID, 20, "正在下载 "+asset.Name+"…")
	n, err := u.downloadToFile(ctx, assetDownloadURL(*asset, token), token, archivePath)
	if err != nil {
		return fail(err.Error())
	}
	if asset.Size > 0 && n != asset.Size {
		return fail(fmt.Sprintf("下载文件大小不一致（期望 %d 字节，实际 %d 字节）", asset.Size, n))
	}

	if cs := findChecksumAsset(rel.Assets); cs != nil {
		u.progress(opts.JobID, 45, "正在校验发布包…")
		text, err := u.downloadBytes(ctx, assetDownloadURL(*cs, token), token)
		if err != nil {
			return fail("下载校验文件失败：" + err.Error())
		}
		expected, found := parseChecksums(string(text), asset.Name)
		if !found {
			return fail("校验文件中未找到 " + asset.Name + " 的 SHA-256 校验值")
		}
		actual, err := sha256File(archivePath)
		if err != nil {
			return fail("计算校验值失败：" + err.Error())
		}
		if !strings.EqualFold(actual, expected) {
			return fail("SHA-256 校验失败，发布包可能已损坏或被篡改")
		}
	}

	u.progress(opts.JobID, 70, "正在解压新版本…")
	newPath, err := extractPolaris(archivePath, filepath.Dir(exe))
	if err != nil {
		return fail(err.Error())
	}
	_ = os.Remove(archivePath)
	u.progress(opts.JobID, 85, "正在替换可执行文件…")
	if err := os.Rename(newPath, exe); err != nil {
		_ = os.Remove(newPath)
		return fail("替换可执行文件失败：" + err.Error())
	}

	msg := fmt.Sprintf("已更新到 %s，正在重启服务", tag)
	u.finishUpdate(opts.JobID, opts.HistoryID, "done", msg)
	slog.Info("binary update installed, restarting process", "version", tag, "path", exe)
	if err := syscall.Exec(exe, os.Args, os.Environ()); err != nil {
		errMsg := "新版本已写入，但重启进程失败：" + err.Error() + "，请手动重启服务"
		u.finishUpdate(opts.JobID, opts.HistoryID, "failed", errMsg)
		return errors.New(errMsg)
	}
	return nil
}
