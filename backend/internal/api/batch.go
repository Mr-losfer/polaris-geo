package api

import (
	"context"
	"fmt"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/ai"
	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

func (s *Server) runBatchJob(jobID int64, keywords []store.Keyword) {
	total := len(keywords)
	if total == 0 {
		_ = s.st.FinishJob(jobID, "done", "没有需要生成的关键词")
		return
	}
	_ = s.st.UpdateJob(jobID, "running", 0, fmt.Sprintf("开始生成，共 %d 篇", total))
	success, failed := 0, 0
	for i, k := range keywords {
		if s.baseCtx.Err() != nil {
			_ = s.st.FinishJob(jobID, "failed", fmt.Sprintf("任务已取消：成功 %d 篇，失败 %d 篇", success, failed))
			return
		}
		progress := i * 100 / total
		_ = s.st.UpdateJob(jobID, "running", progress, fmt.Sprintf("正在生成 (%d/%d)：%s", i+1, total, k.Keyword))
		ctx, cancel := context.WithTimeout(s.baseCtx, 240*time.Second)
		res, err := s.resolveGenerate(&generateReq{KeywordID: k.ID})
		var g *ai.Generated
		if err == nil {
			g, err = ai.NewGenerator(res.settings).GenerateArticle(ctx, res.genReq, nil)
		}
		cancel()
		if err != nil {
			failed++
			s.logger.Warn("batch generate failed", "keyword", k.Keyword, "error", err.Error())
			continue
		}
		if _, err := s.persistGenerated(res, g); err != nil {
			failed++
			s.logger.Warn("batch save failed", "keyword", k.Keyword, "error", err.Error())
			continue
		}
		success++
	}
	msg := fmt.Sprintf("批量完成：成功 %d 篇，失败 %d 篇", success, failed)
	status := "done"
	if success == 0 && failed > 0 {
		status = "failed"
	}
	_ = s.st.UpdateJob(jobID, "running", 99, msg)
	_ = s.st.FinishJob(jobID, status, msg)
}
