package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/ai"
	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

type generateReq struct {
	Keyword     string `json:"keyword"`
	KeywordID   int64  `json:"keyword_id"`
	Title       string `json:"title"`
	Angle       string `json:"angle"`
	Tone        string `json:"tone"`
	Length      string `json:"length"`
	AutoPublish bool   `json:"auto_publish"`
}

type resolvedGen struct {
	keyword     *store.Keyword
	genReq      ai.GenRequest
	settings    ai.Settings
	autoPublish bool
}

func (s *Server) resolveGenerate(req *generateReq) (*resolvedGen, error) {
	var k *store.Keyword
	if req.KeywordID > 0 {
		found, err := s.st.GetKeyword(req.KeywordID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil, &httpErr{http.StatusNotFound, "关键词不存在", "not_found"}
			}
			return nil, err
		}
		k = found
	} else {
		kw := strings.TrimSpace(req.Keyword)
		if kw == "" {
			return nil, &httpErr{http.StatusBadRequest, "请提供关键词或关键词 ID", "invalid_keyword"}
		}
		if len([]rune(kw)) > 200 {
			return nil, &httpErr{http.StatusBadRequest, "关键词不能超过 200 字", "invalid_keyword"}
		}
		found, err := s.st.GetKeywordByText(kw)
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				return nil, err
			}
			locale := s.st.StringSetting("site.default_language", "zh-CN")
			if locale == "" {
				locale = "zh-CN"
			}
			fresh := &store.Keyword{Keyword: kw, Intent: "informational", Priority: 50, Status: "active", Locale: locale}
			if cerr := s.st.CreateKeyword(fresh); cerr != nil {
				if errors.Is(cerr, store.ErrConflict) {
					if again, gerr := s.st.GetKeywordByText(kw); gerr == nil {
						found = again
					} else {
						return nil, cerr
					}
				} else {
					return nil, cerr
				}
			} else {
				found = fresh
			}
		}
		k = found
	}

	length := strings.ToLower(strings.TrimSpace(req.Length))
	if length == "" {
		length = "medium"
	}
	if length != "short" && length != "medium" && length != "long" {
		return nil, &httpErr{http.StatusBadRequest, "篇幅参数不支持，仅支持 short、medium、long", "invalid_length"}
	}

	site := s.loadSiteSettings()
	tone := strings.TrimSpace(req.Tone)
	if tone == "" {
		tone = site.DefaultTone
	}
	if tone == "" {
		tone = "专业、克制、可验证"
	}
	brand := strings.TrimSpace(site.BrandName)
	if brand == "" {
		brand = site.SiteName
	}

	settings := ai.LoadSettings(s.st)
	if !settings.Enabled {
		return nil, &httpErr{http.StatusBadRequest, "AI 生成已在设置中关闭，请先在设置中启用", "ai_disabled"}
	}
	if strings.TrimSpace(settings.Model) == "" {
		return nil, &httpErr{http.StatusBadRequest, "尚未配置 AI 模型，请先在设置中填写", "ai_not_configured"}
	}

	return &resolvedGen{
		keyword: k,
		genReq: ai.GenRequest{
			Keyword:  k.Keyword,
			Title:    strings.TrimSpace(req.Title),
			Angle:    strings.TrimSpace(req.Angle),
			Tone:     tone,
			Length:   length,
			Brand:    brand,
			SiteName: site.SiteName,
			CTA:      site.DefaultCTA,
			Language: site.DefaultLanguage,
		},
		settings:    settings,
		autoPublish: req.AutoPublish,
	}, nil
}

func (s *Server) uniqueArticleSlug(base string) string {
	if base == "" {
		base = fmt.Sprintf("article-%d", time.Now().Unix())
	}
	if exists, err := s.st.ArticleSlugExists(base, 0); err == nil && !exists {
		return base
	}
	for i := 2; i < 1000; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if exists, err := s.st.ArticleSlugExists(cand, 0); err == nil && !exists {
			return cand
		}
	}
	return fmt.Sprintf("%s-%d", base, time.Now().UnixNano())
}

func (s *Server) schemaFor(a *store.Article, faq []ai.FAQItem, site siteSettings) string {
	brand := site.BrandName
	if brand == "" {
		brand = site.SiteName
	}
	return ai.MarshalSchema(ai.SchemaInput{
		Title:       a.Title,
		Description: a.MetaDescription,
		Slug:        a.Slug,
		SiteURL:     site.SiteURL,
		SiteName:    site.SiteName,
		Brand:       brand,
		Author:      site.DefaultAuthor,
		Language:    site.DefaultLanguage,
		Keyword:     a.Keyword,
		TargetURL:   a.TargetURL,
		FAQ:         faq,
		PublishedAt: a.PublishedAt.Int64,
		UpdatedAt:   a.UpdatedAt,
	})
}

func (s *Server) persistGenerated(res *resolvedGen, g *ai.Generated) (*store.ArticleWithStats, error) {
	site := s.loadSiteSettings()
	now := time.Now().Unix()
	art := &store.Article{
		KeywordID:       sql.NullInt64{Int64: res.keyword.ID, Valid: true},
		Keyword:         res.keyword.Keyword,
		Title:           g.Title,
		Slug:            s.uniqueArticleSlug(g.Slug),
		MetaDescription: g.MetaDescription,
		Excerpt:         g.Excerpt,
		ContentMD:       g.ContentMD,
		ContentHTML:     g.ContentHTML,
		FAQJSON:         marshalFAQ(g.FAQ),
		Status:          "draft",
		Model:           g.Model,
		WordCount:       g.WordCount,
		ReadingMinutes:  g.ReadingMinutes,
		TargetURL:       g.TargetURL,
		Error:           g.ParseError,
	}
	if res.autoPublish {
		art.Status = "published"
		art.PublishedAt = sql.NullInt64{Int64: now, Valid: true}
	}
	art.SchemaJSON = s.schemaFor(art, g.FAQ, site)
	if err := s.st.CreateArticle(art); err != nil {
		if errors.Is(err, store.ErrConflict) {
			art.Slug = s.uniqueArticleSlug(art.Slug)
			if err = s.st.CreateArticle(art); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	return s.st.GetArticle(art.ID)
}

func (s *Server) handleGenerateArticle(w http.ResponseWriter, r *http.Request) {
	var req generateReq
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.resolveGenerate(&req)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 240*time.Second)
	defer cancel()
	gen := ai.NewGenerator(res.settings)
	g, err := gen.GenerateArticle(ctx, res.genReq, nil)
	if err != nil {
		writeError(w, http.StatusBadGateway, "AI 生成失败："+err.Error(), "ai_error")
		return
	}
	saved, err := s.persistGenerated(res, g)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "保存文章失败："+err.Error(), "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"article": toArticleDTO(saved)})
}

// handleGenerateArticleAsync creates a detached generation job and returns immediately.
// This avoids relying on long-lived HTTP/SSE connections, which can be cut off by
// browser preview tunnels or reverse proxies during slow reasoning-model generation.
func (s *Server) handleGenerateArticleAsync(w http.ResponseWriter, r *http.Request) {
	var req generateReq
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.resolveGenerate(&req)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	jobID, err := s.st.CreateJob("article", "pending", "已提交生成任务", "{}")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "创建生成任务失败："+err.Error(), "internal_error")
		return
	}
	go s.runAsyncGenerate(jobID, res)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"job_id":  jobID,
		"status":  "pending",
		"message": "已提交生成任务，请轮询任务状态",
	})
}

func (s *Server) runAsyncGenerate(jobID int64, res *resolvedGen) {
	ctx, cancel := context.WithTimeout(s.baseCtx, 300*time.Second)
	defer cancel()
	if err := s.st.UpdateJob(jobID, "running", 10, "正在请求 AI 生成 GEO 文章"); err != nil {
		s.logger.Warn("更新生成任务状态失败", "job_id", jobID, "error", err)
	}
	gen := ai.NewGenerator(res.settings)
	g, err := gen.GenerateArticle(ctx, res.genReq, nil)
	if err != nil {
		msg := "AI 生成失败：" + err.Error()
		_ = s.st.FinishJob(jobID, "failed", msg)
		s.logger.Warn("异步文章生成失败", "job_id", jobID, "error", err)
		return
	}
	if err := s.st.UpdateJob(jobID, "running", 80, "正在保存结构化文章"); err != nil {
		s.logger.Warn("更新生成任务状态失败", "job_id", jobID, "error", err)
	}
	saved, err := s.persistGenerated(res, g)
	if err != nil {
		msg := "保存文章失败：" + err.Error()
		_ = s.st.FinishJob(jobID, "failed", msg)
		s.logger.Error("异步保存文章失败", "job_id", jobID, "error", err)
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"article_id":     saved.ID,
		"article_title":  saved.Title,
		"article_slug":   saved.Slug,
		"article_status": saved.Status,
		"word_count":     saved.WordCount,
	})
	_ = s.st.SetJobPayload(jobID, string(payload))
	_ = s.st.FinishJob(jobID, "done", "文章已生成")
}

func (s *Server) handleGenerateArticleStream(w http.ResponseWriter, r *http.Request) {
	var req generateReq
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.resolveGenerate(&req)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "当前环境不支持流式响应", "internal_error")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	// Serialize all writes (events + keepalive comments) because ResponseWriter
	// is not safe for concurrent use. Periodic SSE comments keep reverse proxies
	// (e.g. Nginx default proxy_read_timeout 60s) from dropping long AI generations.
	var writeMu sync.Mutex
	writeRaw := func(raw string) bool {
		writeMu.Lock()
		defer writeMu.Unlock()
		if _, werr := fmt.Fprint(w, raw); werr != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	writeRaw(": connected\n\n")
	stopKeepalive := make(chan struct{})
	defer close(stopKeepalive)
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopKeepalive:
				return
			case <-ticker.C:
				if !writeRaw(": keepalive\n\n") {
					return
				}
			}
		}
	}()

	writeEvent := func(v any) bool {
		b, merr := json.Marshal(v)
		if merr != nil {
			return false
		}
		return writeRaw("data: " + string(b) + "\n\n")
	}

	ctx, cancel := context.WithTimeout(r.Context(), 300*time.Second)
	defer cancel()
	gen := ai.NewGenerator(res.settings)
	disconnected := false
	g, gerr := gen.GenerateArticle(ctx, res.genReq, func(delta string) {
		if disconnected {
			return
		}
		if !writeEvent(map[string]any{"type": "delta", "text": delta}) {
			disconnected = true
		}
	})
	if gerr != nil {
		writeEvent(map[string]any{"type": "error", "message": "AI 生成失败：" + gerr.Error()})
		return
	}
	if disconnected {
		return
	}
	saved, serr := s.persistGenerated(res, g)
	if serr != nil {
		writeEvent(map[string]any{"type": "error", "message": "保存文章失败：" + serr.Error()})
		return
	}
	writeEvent(map[string]any{"type": "done", "article": toArticleDTO(saved)})
}
