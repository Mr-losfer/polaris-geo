package updater

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

// RunHelperCommand handles `polaris self-update helper --target <id> --name <name> --image <image>`.
// It runs inside the helper container on the new image, using the mounted docker
// socket and the mounted data volume (same POLARIS_DB_PATH) to update job state.
func RunHelperCommand(args []string, helperVersion string) int {
	if len(args) == 0 || args[0] != "helper" {
		fmt.Fprintln(os.Stderr, "用法: polaris self-update helper --target <容器ID> --name <容器名> --image <新镜像>")
		return 2
	}
	fs := flag.NewFlagSet("helper", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	target := fs.String("target", "", "target container id")
	name := fs.String("name", "", "target container name")
	image := fs.String("image", "", "new image reference")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if strings.TrimSpace(*target) == "" || strings.TrimSpace(*name) == "" || strings.TrimSpace(*image) == "" {
		fmt.Fprintln(os.Stderr, "错误: --target、--name、--image 均为必填参数")
		fs.Usage()
		return 2
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	logf := func(format string, a ...any) {
		logger.Info(fmt.Sprintf(format, a...))
	}
	logf("polaris update helper %s starting: target=%s name=%s image=%s", helperVersion, *target, *name, *image)

	// DB updates are best-effort; the container rebuild must still proceed.
	dbPath := strings.TrimSpace(os.Getenv("POLARIS_DB_PATH"))
	if dbPath == "" {
		dbPath = "./data/polaris.db"
	}
	var st *store.Store
	var jobID, historyID int64
	if opened, err := store.Open(dbPath); err != nil {
		logf("warning: open database %s failed: %v", dbPath, err)
	} else {
		st = opened
		defer st.Close()
		if j, err := st.LatestUpdateJob(); err == nil && (j.Status == "running" || j.Status == "pending") {
			jobID = j.ID
		}
		if h, err := st.LatestUpdateHistory(); err == nil && (h.Status == "running" || h.Status == "pending") {
			historyID = h.ID
		}
	}
	mark := func(status, msg string) {
		if st == nil {
			return
		}
		if jobID > 0 {
			if status == "done" {
				_ = st.FinishJob(jobID, "done", msg)
			} else {
				_ = st.FinishJob(jobID, "failed", msg)
			}
		}
		if historyID > 0 {
			_ = st.UpdateHistoryStatus(historyID, status, msg)
		}
	}
	if st != nil && jobID > 0 {
		_ = st.UpdateJob(jobID, "running", 30, "更新助手已启动，正在重建容器…")
	}

	socket := strings.TrimSpace(os.Getenv("POLARIS_DOCKER_SOCK"))
	if socket == "" {
		socket = "/var/run/docker.sock"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if err := runDockerHelper(ctx, socket, strings.TrimSpace(*target), strings.TrimSpace(*name), strings.TrimSpace(*image), logf); err != nil {
		msg := "Docker 更新失败：" + err.Error()
		logf("ERROR: %s", msg)
		mark("failed", msg)
		return 1
	}
	msg := fmt.Sprintf("已更新到 %s 并重建启动新容器", *image)
	mark("done", msg)
	logf("%s", msg)
	return 0
}
