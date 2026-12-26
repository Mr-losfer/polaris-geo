package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/ai"
	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
	"github.com/Mr-losfer/polaris-geo/backend/internal/submitter"
)

func (s *Server) handleListArticles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	page, pageSize = parsePage(page, pageSize)
	var keywordID int64
	if v := strings.TrimSpace(q.Get("keyword_id")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			keywordID = n
		}
	}
	items, total, err := s.st.ListArticles(q.Get("q"), q.Get("status"), keywordID, page, pageSize)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询文章失败", "internal_error")
		return
	}
	out := make([]articleListItemDTO, 0, len(items))
	for i := range items {
		out = append(out, toArticleListItem(&items[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": out, "total": total, "page": page, "page_size": pageSize,
	})
}

func (s *Server) handleGetArticle(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的文章 ID", "bad_request")
		return
	}
	a, err := s.st.GetArticle(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "文章不存在", "not_found")
			return
		}
		writeError(w, http.StatusInternalServerError, "读取文章失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, toArticleDTO(a))
}

type updateArticleReq struct {
	Title           *string       `json:"title"`
	MetaDescription *string       `json:"meta_description"`
	Excerpt         *string       `json:"excerpt"`
	ContentMD       *string       `json:"content_md"`
	FAQ             *[]ai.FAQItem `json:"faq"`
	TargetURL       *string       `json:"target_url"`
}

func (s *Server) handleUpdateArticle(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的文章 ID", "bad_request")
		return
	}
	current, err := s.st.GetArticle(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "文章不存在", "not_found")
			return
		}
		writeError(w, http.StatusInternalServerError, "读取文章失败", "internal_error")
		return
	}
	var req updateArticleReq
	if !decodeJSON(w, r, &req) {
		return
	}
	a := current.Article
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			writeError(w, http.StatusBadRequest, "标题不能为空", "invalid_title")
			return
		}
		a.Title = title
	}
	if req.MetaDescription != nil {
		a.MetaDescription = ai.TruncateRunes(strings.TrimSpace(*req.MetaDescription), 160)
	}
	if req.Excerpt != nil {
		a.Excerpt = strings.TrimSpace(*req.Excerpt)
	}
	if req.ContentMD != nil {
		a.ContentMD = *req.ContentMD
		a.ContentHTML = ai.RenderMarkdown(a.ContentMD)
		total, cjk, latin := ai.CountWords(a.ContentMD)
		a.WordCount = total
		a.ReadingMinutes = ai.ReadingMinutes(cjk, latin)
	}
	var faq []ai.FAQItem
	if req.FAQ != nil {
		faq = make([]ai.FAQItem, 0, len(*req.FAQ))
		for _, it := range *req.FAQ {
			q := strings.TrimSpace(it.Q)
			an := strings.TrimSpace(it.A)
			if q == "" || an == "" {
				continue
			}
			faq = append(faq, ai.FAQItem{Q: q, A: an})
		}
		a.FAQJSON = marshalFAQ(faq)
	} else {
		faq = parseFAQ(a.FAQJSON)
	}
	if req.TargetURL != nil {
		a.TargetURL = strings.TrimSpace(*req.TargetURL)
	}
	a.UpdatedAt = time.Now().Unix()
	a.SchemaJSON = s.schemaFor(&a, faq, s.loadSiteSettings())
	if err := s.st.UpdateArticle(&a); err != nil {
		writeError(w, http.StatusInternalServerError, "保存文章失败", "internal_error")
		return
	}
	saved, err := s.st.GetArticle(a.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取文章失败", "internal_error")
		return
	}
	// Return article fields at top level and under "article" for compatibility.
	if saved.Status == "published" {
		s.triggerAutoSubmit(&saved.Article, false)
	}
	dto := toArticleDTO(saved)
	raw, _ := json.Marshal(dto)
	resp := map[string]any{}
	_ = json.Unmarshal(raw, &resp)
	resp["article"] = dto
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleDeleteArticle(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的文章 ID", "bad_request")
		return
	}
	if err := s.st.DeleteArticle(id); err != nil {
		writeError(w, http.StatusInternalServerError, "删除文章失败", "internal_error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePublishArticle(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的文章 ID", "bad_request")
		return
	}
	current, err := s.st.GetArticle(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "文章不存在", "not_found")
			return
		}
		writeError(w, http.StatusInternalServerError, "读取文章失败", "internal_error")
		return
	}
	a := current.Article
	if strings.TrimSpace(a.Title) == "" {
		writeError(w, http.StatusBadRequest, "标题为空，无法发布", "invalid_title")
		return
	}
	if strings.TrimSpace(a.Slug) == "" {
		base := ai.CleanSlug(a.Keyword)
		if base == "" {
			base = "article"
		}
		a.Slug = s.uniqueArticleSlug(base)
	}
	now := time.Now().Unix()
	a.Status = "published"
	if !a.PublishedAt.Valid || a.PublishedAt.Int64 == 0 {
		a.PublishedAt = sql.NullInt64{Int64: now, Valid: true}
	}
	a.UpdatedAt = now
	a.SchemaJSON = s.schemaFor(&a, parseFAQ(a.FAQJSON), s.loadSiteSettings())
	if err := s.st.UpdateArticle(&a); err != nil {
		writeError(w, http.StatusInternalServerError, "发布文章失败", "internal_error")
		return
	}
	saved, err := s.st.GetArticle(a.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取文章失败", "internal_error")
		return
	}
	s.triggerAutoSubmit(&saved.Article, true)
	writeJSON(w, http.StatusOK, map[string]any{"article": toArticleDTO(saved)})
}

func (s *Server) handleUnpublishArticle(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的文章 ID", "bad_request")
		return
	}
	current, err := s.st.GetArticle(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "文章不存在", "not_found")
			return
		}
		writeError(w, http.StatusInternalServerError, "读取文章失败", "internal_error")
		return
	}
	a := current.Article
	a.Status = "draft"
	a.UpdatedAt = time.Now().Unix()
	a.SchemaJSON = s.schemaFor(&a, parseFAQ(a.FAQJSON), s.loadSiteSettings())
	if err := s.st.UpdateArticle(&a); err != nil {
		writeError(w, http.StatusInternalServerError, "下线文章失败", "internal_error")
		return
	}
	saved, err := s.st.GetArticle(a.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取文章失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"article": toArticleDTO(saved)})
}

// triggerAutoSubmit 在发布/更新已发布文章后异步触发自动提交，不阻塞文章主流程。
func (s *Server) triggerAutoSubmit(a *store.Article, onPublish bool) {
	key := submitter.KeyAutoOnUpdate
	if onPublish {
		key = submitter.KeyAutoOnPublish
	}
	if !s.st.BoolSetting(key, true) {
		return
	}
	site := strings.TrimRight(strings.TrimSpace(s.st.StringSetting("site.url", "")), "/")
	if !validSubmitURL(site) {
		return
	}
	engines := submitter.ActiveSubmitEngines(s.st)
	if len(engines) == 0 {
		return
	}
	url := articleBlogURL(site, a)
	go s.runner().Run(s.baseCtx, submitter.RunOptions{
		Engines: engines,
		Targets: []submitter.Target{{URL: url, ArticleID: a.ID, UpdatedAt: a.UpdatedAt}},
		Mode:    "auto",
	})
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的任务 ID", "bad_request")
		return
	}
	job, err := s.st.GetJob(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "任务不存在", "not_found")
			return
		}
		writeError(w, http.StatusInternalServerError, "读取任务失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, toJobDTO(job))
}
