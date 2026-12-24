package updater

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// applyDocker pulls the new image and starts a helper container that stops,
// replaces and restarts this container. Requires docker.sock (not testable in
// this sandbox; must be verified in a real Docker environment).
func (u *Updater) applyDocker(ctx context.Context, opts ApplyOptions) error {
	fail := func(msg string) error {
		msg = "Docker 更新失败：" + msg
		u.finishUpdate(opts.JobID, opts.HistoryID, "failed", msg)
		return errors.New(msg)
	}
	dc := newDockerClient(u.socketPath())
	repo := strings.ToLower(u.repo())
	tag := strings.TrimSpace(opts.Version)
	if tag == "" {
		tag = "latest"
	}
	image := "ghcr.io/" + repo + ":" + tag

	u.progress(opts.JobID, 5, "正在定位当前容器…")
	targetID, targetName, err := dc.findCurrent(ctx)
	if err != nil {
		return fail(err.Error())
	}

	u.progress(opts.JobID, 15, "正在拉取镜像 "+image+"…")
	if err := dc.pullImage(ctx, "ghcr.io/"+repo, tag); err != nil {
		return fail(err.Error())
	}

	u.progress(opts.JobID, 55, "正在读取当前容器配置…")
	orig, err := dc.inspect(ctx, targetID)
	if err != nil {
		return fail("读取当前容器配置失败：" + err.Error())
	}

	helperName := fmt.Sprintf("%s-updater-%d", targetName, time.Now().Unix())
	body := BuildHelperCreateBody(orig, image, targetID, targetName, image)

	u.progress(opts.JobID, 70, "正在创建更新助手容器…")
	helperID, err := dc.create(ctx, helperName, body)
	if err != nil {
		return fail("创建更新助手容器失败：" + err.Error())
	}

	u.progress(opts.JobID, 85, "正在启动更新助手容器…")
	if err := dc.start(ctx, helperID); err != nil {
		cctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		_ = dc.remove(cctx, helperID, true)
		cancel()
		return fail("启动更新助手容器失败：" + err.Error())
	}

	u.progress(opts.JobID, 90, "更新助手已启动，等待其停止并重建当前容器…")
	timer := time.NewTimer(90 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		// The helper normally stops this container well before the timeout.
		if u.Store != nil && opts.JobID > 0 {
			if job, jerr := u.Store.GetJob(opts.JobID); jerr == nil && (job.Status == "done" || job.Status == "failed") {
				if job.Status == "done" {
					return nil
				}
				return errors.New(job.Message)
			}
		}
		msg := "Docker 更新失败：等待更新助手接管超时（90 秒），请执行 docker logs " + helperName + " 查看更新助手日志"
		u.finishUpdate(opts.JobID, opts.HistoryID, "failed", msg)
		return errors.New(msg)
	}
}

// runDockerHelper performs the stop -> rename -> recreate -> start sequence.
// The old container is kept renamed until the new one is running, enabling rollback.
// Requires a real Docker environment to verify.
func runDockerHelper(ctx context.Context, socket, targetID, targetName, newImage string, logf func(string, ...any)) error {
	dc := newDockerClient(socket)
	logf("inspecting target container %s", targetID)
	orig, err := dc.inspect(ctx, targetID)
	if err != nil {
		return fmt.Errorf("读取目标容器配置失败：%w", err)
	}
	if orig.Name != "" {
		targetName = strings.TrimPrefix(orig.Name, "/")
	}
	if targetName == "" {
		return errors.New("目标容器名称为空")
	}
	ts := time.Now().Unix()
	oldName := fmt.Sprintf("%s-old-%d", targetName, ts)

	rollback := func(reason string) error {
		logf("rollback triggered: %s", reason)
		rbCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		// Best-effort restore old container name and start it again.
		_ = dc.rename(rbCtx, targetID, targetName)
		if err := dc.start(rbCtx, targetID); err != nil {
			return fmt.Errorf("%s；回滚启动旧容器也失败：%v", reason, err)
		}
		return fmt.Errorf("%s；已回滚并重新启动旧容器", reason)
	}

	logf("stopping old container %s", targetName)
	if err := dc.stop(ctx, targetID, 15); err != nil {
		return fmt.Errorf("停止旧容器失败：%w", err)
	}
	logf("renaming old container to %s", oldName)
	if err := dc.rename(ctx, targetID, oldName); err != nil {
		return rollback("重命名旧容器失败：" + err.Error())
	}

	body := BuildRebuildCreateBody(orig, newImage)
	logf("creating new container %s with image %s", targetName, newImage)
	newID, err := dc.create(ctx, targetName, body)
	if err != nil {
		return rollback("创建新容器失败：" + err.Error())
	}
	logf("starting new container %s", newID)
	if err := dc.start(ctx, newID); err != nil {
		rmCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		_ = dc.remove(rmCtx, newID, true)
		cancel()
		return rollback("启动新容器失败：" + err.Error())
	}
	logf("new container %s is running; removing old container %s", newID, targetID)
	if err := dc.remove(ctx, targetID, true); err != nil {
		logf("warning: failed to remove old container: %v", err)
	}
	logf("update finished successfully")
	return nil
}
