package submitter

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

// Target 是单个待提交 URL 及其可选的文章来源（UpdatedAt 用于去重）。
type Target struct {
	URL       string
	ArticleID int64
	UpdatedAt int64
}

// RunOptions 是一次提交任务的执行参数。
type RunOptions struct {
	JobID   int64 // 为 0 时不更新 jobs 表（自动触发/定时补提交/连通测试）
	Engines []string
	Targets []Target
	Mode    string // auto|manual|scheduled|test
	Force   bool   // 仅 manual 模式可忽略去重
}

// RunStats 是一次提交任务的执行统计。
type RunStats struct {
	Done    int
	Total   int
	Success int
	Failed  int
	Skipped int
}

// Runner 负责批量提交、去重、日志落库与 job 进度更新。
type Runner struct {
	Store  *store.Store
	Logger *slog.Logger
}

func (r *Runner) logWarn(msg string, args ...any) {
	if r.Logger != nil {
		r.Logger.Warn(msg, args...)
	}
}

// Run 按引擎分批提交；不把网络请求包在数据库事务里，避免单连接阻塞。
func (r *Runner) Run(ctx context.Context, opts RunOptions) RunStats {
	if opts.Mode == "" {
		opts.Mode = "manual"
	}
	cfgByEngine := LoadEngineConfigs(r.Store)
	stats := RunStats{Total: len(opts.Engines) * len(opts.Targets)}
	message := func() string {
		return fmt.Sprintf("已完成 %d/%d，成功 %d，失败 %d", stats.Done, stats.Total, stats.Success, stats.Failed)
	}
	updateJob := func(status string) {
		if opts.JobID <= 0 {
			return
		}
		pct := 100
		if stats.Total > 0 {
			pct = stats.Done * 100 / stats.Total
		}
		if status != "" {
			_ = r.Store.FinishJob(opts.JobID, "done", message())
		} else {
			_ = r.Store.UpdateJob(opts.JobID, "running", pct, message())
		}
	}
	updateJob("")

engineLoop:
	for _, engineID := range opts.Engines {
		if err := ctx.Err(); err != nil {
			break engineLoop
		}
		cfg, ok := cfgByEngine[engineID]
		if !ok || !SupportsServerSubmit(engineID) || !IsConfigured(engineID, cfg) {
			for _, t := range opts.Targets {
				r.writeLog(engineID, t, opts.Mode, "failed", 0, 0, "引擎未启用或未配置凭据", "")
				stats.Failed++
				stats.Done++
			}
			updateJob("")
			continue
		}
		batch := BatchLimit(engineID, cfg.WebhookBatchMode)
		if batch <= 0 {
			batch = 1
		}
		for start := 0; start < len(opts.Targets); start += batch {
			if err := ctx.Err(); err != nil {
				break engineLoop
			}
			end := start + batch
			if end > len(opts.Targets) {
				end = len(opts.Targets)
			}
			pending := make([]Target, 0, end-start)
			for _, t := range opts.Targets[start:end] {
				skip, err := ShouldSkipByDedup(
					opts.Force && opts.Mode == "manual", t.UpdatedAt,
					r.Store.HasRecentSuccessfulSubmission, t.URL, engineID,
				)
				if err != nil {
					r.logWarn("submission dedup check failed", "engine", engineID, "url", t.URL, "error", err.Error())
					r.writeLog(engineID, t, opts.Mode, "failed", 0, 0, "去重检查失败，请稍后重试", "")
					stats.Failed++
					stats.Done++
					continue
				}
				if skip {
					stats.Skipped++
					stats.Done++
					continue
				}
				pending = append(pending, t)
			}
			if len(pending) == 0 {
				updateJob("")
				continue
			}
			urls := make([]string, 0, len(pending))
			for _, t := range pending {
				urls = append(urls, t.URL)
			}
			res, err := Submit(ctx, engineID, cfg, urls)
			for _, t := range pending {
				if err != nil {
					r.writeLog(engineID, t, opts.Mode, "failed", res.HTTPStatus, 0, err.Error(), res.ResponseJSON)
					stats.Failed++
				} else if reason, rejected := res.Rejected[t.URL]; rejected {
					r.writeLog(engineID, t, opts.Mode, "failed", res.HTTPStatus, 0, "上游拒绝："+reason, res.ResponseJSON)
					stats.Failed++
				} else {
					r.writeLog(engineID, t, opts.Mode, "success", res.HTTPStatus, 1, res.Message, res.ResponseJSON)
					stats.Success++
				}
				stats.Done++
			}
			updateJob("")
		}
	}
	updateJob("done")
	return stats
}

func (r *Runner) writeLog(engine string, t Target, mode, status string, httpStatus, submitted int, msg, respJSON string) {
	entry := &store.SubmissionLog{
		Engine:         engine,
		URL:            t.URL,
		Mode:           mode,
		Status:         status,
		HTTPStatus:     httpStatus,
		SubmittedCount: submitted,
		Message:        msg,
		ResponseJSON:   respJSON,
	}
	if t.ArticleID > 0 {
		entry.ArticleID = sql.NullInt64{Int64: t.ArticleID, Valid: true}
	}
	if err := r.Store.InsertSubmissionLog(entry); err != nil {
		r.logWarn("insert submission log failed", "engine", engine, "url", t.URL, "error", err.Error())
	}
}
