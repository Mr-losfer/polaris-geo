package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

var keywordIntents = map[string]bool{
	"informational": true,
	"commercial":    true,
	"transactional": true,
	"brand":         true,
}

func validKeywordStatus(v string) bool { return v == "active" || v == "paused" }

func (s *Server) handleListKeywords(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	page, pageSize = parsePage(page, pageSize)
	items, total, err := s.st.ListKeywords(q.Get("q"), q.Get("status"), page, pageSize)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询关键词失败", "internal_error")
		return
	}
	out := make([]keywordDTO, 0, len(items))
	for i := range items {
		out = append(out, toKeywordDTO(&items[i].Keyword, items[i].ArticleCount))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": out, "total": total, "page": page, "page_size": pageSize,
	})
}

type createKeywordReq struct {
	Keyword   string `json:"keyword"`
	Intent    string `json:"intent"`
	TargetURL string `json:"target_url"`
	Priority  *int   `json:"priority"`
	Locale    string `json:"locale"`
}

func (s *Server) handleCreateKeyword(w http.ResponseWriter, r *http.Request) {
	var req createKeywordReq
	if !decodeJSON(w, r, &req) {
		return
	}
	kw := strings.TrimSpace(req.Keyword)
	if kw == "" || len([]rune(kw)) > 200 {
		writeError(w, http.StatusBadRequest, "关键词不能为空且不超过 200 字", "invalid_keyword")
		return
	}
	intent := strings.TrimSpace(req.Intent)
	if intent == "" {
		intent = "informational"
	}
	if !keywordIntents[intent] {
		writeError(w, http.StatusBadRequest, "关键词意图参数无效", "invalid_intent")
		return
	}
	priority := 50
	if req.Priority != nil {
		priority = *req.Priority
	}
	if priority < 0 || priority > 100 {
		writeError(w, http.StatusBadRequest, "优先级需在 0–100 之间", "invalid_priority")
		return
	}
	locale := strings.TrimSpace(req.Locale)
	if locale == "" {
		locale = s.st.StringSetting("site.default_language", "zh-CN")
		if locale == "" {
			locale = "zh-CN"
		}
	}
	k := &store.Keyword{
		Keyword: kw, Intent: intent, TargetURL: strings.TrimSpace(req.TargetURL),
		Priority: priority, Status: "active", Locale: locale,
	}
	if err := s.st.CreateKeyword(k); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "关键词已存在", "keyword_exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "创建关键词失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusCreated, toKeywordDTO(k, 0))
}

type bulkKeywordsReq struct {
	Keywords string `json:"keywords"`
}

func splitKeywordInput(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		switch r {
		case '\n', '\r', ',', '，', ';', '；', '\t':
			return true
		}
		return false
	})
	out := make([]string, 0, len(fields))
	seen := map[string]bool{}
	for _, f := range fields {
		kw := strings.TrimSpace(f)
		if kw == "" || len([]rune(kw)) > 200 || seen[kw] {
			continue
		}
		seen[kw] = true
		out = append(out, kw)
		if len(out) >= 1000 {
			break
		}
	}
	return out
}

func (s *Server) handleBulkKeywords(w http.ResponseWriter, r *http.Request) {
	var req bulkKeywordsReq
	if !decodeJSON(w, r, &req) {
		return
	}
	list := splitKeywordInput(req.Keywords)
	if len(list) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"created": 0, "skipped": 0})
		return
	}
	locale := s.st.StringSetting("site.default_language", "zh-CN")
	if locale == "" {
		locale = "zh-CN"
	}
	keywords := make([]store.Keyword, 0, len(list))
	for _, kw := range list {
		keywords = append(keywords, store.Keyword{
			Keyword: kw, Intent: "informational", Priority: 50, Status: "active", Locale: locale,
		})
	}
	created, skipped, err := s.st.BulkCreateKeywords(keywords)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "批量导入关键词失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": created, "skipped": skipped})
}

type updateKeywordReq struct {
	Keyword   *string `json:"keyword"`
	Intent    *string `json:"intent"`
	TargetURL *string `json:"target_url"`
	Priority  *int    `json:"priority"`
	Status    *string `json:"status"`
	Locale    *string `json:"locale"`
}

func (s *Server) handleUpdateKeyword(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的关键词 ID", "bad_request")
		return
	}
	k, err := s.st.GetKeyword(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "关键词不存在", "not_found")
			return
		}
		writeError(w, http.StatusInternalServerError, "读取关键词失败", "internal_error")
		return
	}
	var req updateKeywordReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Keyword != nil {
		kw := strings.TrimSpace(*req.Keyword)
		if kw == "" || len([]rune(kw)) > 200 {
			writeError(w, http.StatusBadRequest, "关键词不能为空且不超过 200 字", "invalid_keyword")
			return
		}
		k.Keyword = kw
	}
	if req.Intent != nil {
		if !keywordIntents[*req.Intent] {
			writeError(w, http.StatusBadRequest, "关键词意图参数无效", "invalid_intent")
			return
		}
		k.Intent = *req.Intent
	}
	if req.TargetURL != nil {
		k.TargetURL = strings.TrimSpace(*req.TargetURL)
	}
	if req.Priority != nil {
		if *req.Priority < 0 || *req.Priority > 100 {
			writeError(w, http.StatusBadRequest, "优先级需在 0–100 之间", "invalid_priority")
			return
		}
		k.Priority = *req.Priority
	}
	if req.Status != nil {
		if !validKeywordStatus(*req.Status) {
			writeError(w, http.StatusBadRequest, "状态仅支持 active 或 paused", "invalid_status")
			return
		}
		k.Status = *req.Status
	}
	if req.Locale != nil {
		if loc := strings.TrimSpace(*req.Locale); loc != "" {
			k.Locale = loc
		}
	}
	if err := s.st.UpdateKeyword(k); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "关键词已存在", "keyword_exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "更新关键词失败", "internal_error")
		return
	}
	count, _ := s.st.KeywordArticleCount(k.ID)
	writeJSON(w, http.StatusOK, toKeywordDTO(k, count))
}

func (s *Server) handleDeleteKeyword(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的关键词 ID", "bad_request")
		return
	}
	if _, err := s.st.GetKeyword(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "关键词不存在", "not_found")
			return
		}
		writeError(w, http.StatusInternalServerError, "读取关键词失败", "internal_error")
		return
	}
	if err := s.st.DeleteKeyword(id); err != nil {
		writeError(w, http.StatusInternalServerError, "删除关键词失败", "internal_error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type batchGenerateReq struct {
	IDs    []int64 `json:"ids"`
	Status string  `json:"status"`
	Limit  int     `json:"limit"`
}

func (s *Server) handleBatchGenerate(w http.ResponseWriter, r *http.Request) {
	var req batchGenerateReq
	if !decodeJSON(w, r, &req) {
		return
	}
	limit := req.Limit
	if len(req.IDs) > 0 {
		if limit <= 0 || limit > len(req.IDs) {
			limit = len(req.IDs)
		}
		if limit > 50 {
			limit = 50
		}
	} else {
		if limit <= 0 {
			limit = 10
		}
		if limit > 50 {
			limit = 50
		}
	}
	status := strings.TrimSpace(req.Status)
	if len(req.IDs) == 0 && status == "" {
		status = "active"
	}
	keywords, err := s.st.KeywordsForBatch(req.IDs, status, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取关键词失败", "internal_error")
		return
	}
	if len(keywords) == 0 {
		writeError(w, http.StatusBadRequest, "没有可生成的关键词", "no_keywords")
		return
	}
	ids := make([]int64, 0, len(keywords))
	for _, k := range keywords {
		ids = append(ids, k.ID)
	}
	payload, _ := json.Marshal(map[string]any{"keyword_ids": ids, "total": len(keywords)})
	jobID, err := s.st.CreateJob("batch_article", "running", "准备开始批量生成…", string(payload))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "创建批量任务失败", "internal_error")
		return
	}
	go s.runBatchJob(jobID, keywords)
	writeJSON(w, http.StatusOK, map[string]any{"job_id": jobID})
}
