package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Mr-losfer/polaris-geo/backend/internal/config"
	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
	"github.com/Mr-losfer/polaris-geo/backend/internal/submitter"
)

var indexNowKeyPattern = regexp.MustCompile(`^[A-Za-z0-9-]{8,128}$`)

func (s *Server) runner() *submitter.Runner {
	return &submitter.Runner{Store: s.st, Logger: s.logger}
}

func articleBlogURL(siteURL string, a *store.Article) string {
	return strings.TrimRight(siteURL, "/") + "/blog/" + url.PathEscape(a.Slug)
}

func validSubmitURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && strings.TrimSpace(u.Hostname()) != ""
}

type submissionsSettingsResponse struct {
	AutoSubmitOnPublish bool                   `json:"auto_submit_on_publish"`
	AutoSubmitOnUpdate  bool                   `json:"auto_submit_on_update"`
	ScheduledRetry      bool                   `json:"scheduled_retry"`
	IndexNowKey         string                 `json:"indexnow_key"`
	IndexNowKeyLocation string                 `json:"indexnow_key_location"`
	BaiduJSScript       string                 `json:"baidu_js_script"`
	Engines             []submitter.EngineMeta `json:"engines"`
}

func (s *Server) loadSubmissionsSettings() submissionsSettingsResponse {
	return submissionsSettingsResponse{
		AutoSubmitOnPublish: s.st.BoolSetting(submitter.KeyAutoOnPublish, true),
		AutoSubmitOnUpdate:  s.st.BoolSetting(submitter.KeyAutoOnUpdate, true),
		ScheduledRetry:      s.st.BoolSetting(submitter.KeyScheduledRetry, true),
		IndexNowKey:         s.st.StringSetting(submitter.KeyIndexNowKey, ""),
		IndexNowKeyLocation: submitter.IndexNowKeyLocation(s.st),
		BaiduJSScript:       submitter.BaiduJSScript,
		Engines:             submitter.BuildEngineMetas(s.st),
	}
}

func (s *Server) handleGetSubmissionSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.loadSubmissionsSettings())
}

type engineSettingUpdate struct {
	Enabled            *bool   `json:"enabled"`
	Key                *string `json:"key"`
	Token              *string `json:"token"`
	APIKey             *string `json:"api_key"`
	ServiceAccountJSON *string `json:"service_account_json"`
	Endpoint           *string `json:"endpoint"`
	Method             *string `json:"method"`
	HeadersJSON        *string `json:"headers_json"`
	BodyTemplate       *string `json:"body_template"`
	BatchMode          *bool   `json:"batch_mode"`
}

type submissionsSettingsUpdate struct {
	AutoSubmitOnPublish *bool                          `json:"auto_submit_on_publish"`
	AutoSubmitOnUpdate  *bool                          `json:"auto_submit_on_update"`
	ScheduledRetry      *bool                          `json:"scheduled_retry"`
	Engines             map[string]engineSettingUpdate `json:"engines"`
}

func boolStr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func (s *Server) handlePutSubmissionSettings(w http.ResponseWriter, r *http.Request) {
	var req submissionsSettingsUpdate
	if !decodeJSON(w, r, &req) {
		return
	}
	updates := map[string]string{}
	setBool := func(key string, p *bool) {
		if p != nil {
			updates[key] = boolStr(*p)
		}
	}
	setBool(submitter.KeyAutoOnPublish, req.AutoSubmitOnPublish)
	setBool(submitter.KeyAutoOnUpdate, req.AutoSubmitOnUpdate)
	setBool(submitter.KeyScheduledRetry, req.ScheduledRetry)

	encrypted := map[string]string{}
	for engineID, e := range req.Engines {
		if !submitter.KnownEngine(engineID) {
			writeError(w, http.StatusBadRequest, "未知的提交引擎："+engineID, "invalid_engine")
			return
		}
		if e.Enabled != nil {
			updates[submitter.EnabledKey(engineID)] = boolStr(*e.Enabled)
		}
		switch engineID {
		case submitter.EngineIndexNow:
			if e.Key != nil {
				key := strings.TrimSpace(*e.Key)
				if key != "" && !indexNowKeyPattern.MatchString(key) {
					writeError(w, http.StatusBadRequest, "IndexNow key 须为 8–128 位字母、数字或连字符", "invalid_indexnow_key")
					return
				}
				if key != "" {
					updates[submitter.KeyIndexNowKey] = key
				}
			}
		case submitter.EngineBaiduAPI:
			if e.Token != nil {
				in := strings.TrimSpace(*e.Token)
				cur := s.st.EncryptedSetting(submitter.KeyBaiduToken)
				if !keepSecretInput(in, cur) {
					encrypted[submitter.KeyBaiduToken] = in
				}
			}
		case submitter.EngineBingAPI:
			if e.APIKey != nil {
				in := strings.TrimSpace(*e.APIKey)
				cur := s.st.EncryptedSetting(submitter.KeyBingAPIKey)
				if !keepSecretInput(in, cur) {
					encrypted[submitter.KeyBingAPIKey] = in
				}
			}
		case submitter.EngineGoogleIndexing:
			if e.ServiceAccountJSON != nil {
				in := strings.TrimSpace(*e.ServiceAccountJSON)
				cur := s.st.EncryptedSetting(submitter.KeyGoogleServiceAccount)
				if !keepSecretInput(in, cur) {
					encrypted[submitter.KeyGoogleServiceAccount] = in
				}
			}
		case submitter.EngineSo360:
			if e.Token != nil {
				in := strings.TrimSpace(*e.Token)
				cur := s.st.EncryptedSetting(submitter.KeySo360Token)
				if !keepSecretInput(in, cur) {
					encrypted[submitter.KeySo360Token] = in
				}
			}
			if e.Endpoint != nil {
				ep := strings.TrimSpace(*e.Endpoint)
				if ep != "" && !validSubmitURL(ep) {
					writeError(w, http.StatusBadRequest, "360 推送 endpoint 须为有效的 http/https 地址", "invalid_endpoint")
					return
				}
				updates[submitter.KeySo360Endpoint] = ep
			}
		case submitter.EngineCustomWebhook:
			if e.Endpoint != nil {
				ep := strings.TrimSpace(*e.Endpoint)
				if ep != "" && !validSubmitURL(ep) {
					writeError(w, http.StatusBadRequest, "Webhook endpoint 须为有效的 http/https 地址", "invalid_endpoint")
					return
				}
				updates[submitter.KeyWebhookEndpoint] = ep
			}
			if e.Method != nil {
				method := strings.ToUpper(strings.TrimSpace(*e.Method))
				if method == "" {
					method = submitter.DefaultWebhookMethod
				}
				if method != http.MethodPost && method != http.MethodPut {
					writeError(w, http.StatusBadRequest, "Webhook method 仅支持 POST 或 PUT", "invalid_method")
					return
				}
				updates[submitter.KeyWebhookMethod] = method
			}
			if e.HeadersJSON != nil {
				h := strings.TrimSpace(*e.HeadersJSON)
				if h != "" && h != "{}" {
					var probe map[string]any
					if json.Unmarshal([]byte(h), &probe) != nil || probe == nil {
						writeError(w, http.StatusBadRequest, "headers_json 须为 JSON 对象", "invalid_headers")
						return
					}
				}
				updates[submitter.KeyWebhookHeaders] = h
			}
			if e.BodyTemplate != nil {
				updates[submitter.KeyWebhookBodyTemplate] = *e.BodyTemplate
			}
			if e.BatchMode != nil {
				updates[submitter.KeyWebhookBatchMode] = boolStr(*e.BatchMode)
			}
			if e.Token != nil {
				in := strings.TrimSpace(*e.Token)
				cur := s.st.EncryptedSetting(submitter.KeyWebhookToken)
				if !keepSecretInput(in, cur) {
					encrypted[submitter.KeyWebhookToken] = in
				}
			}
		}
	}

	if err := s.st.SetSettings(updates); err != nil {
		writeError(w, http.StatusInternalServerError, "保存提交设置失败", "internal_error")
		return
	}
	for k, v := range encrypted {
		if err := s.st.SetEncryptedSetting(k, v); err != nil {
			writeError(w, http.StatusInternalServerError, "保存提交凭据失败", "internal_error")
			return
		}
	}
	if _, err := config.EnsureIndexNowKey(s.st); err != nil {
		writeError(w, http.StatusInternalServerError, "初始化 IndexNow key 失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, s.loadSubmissionsSettings())
}

type submissionSubmitReq struct {
	ArticleIDs   []int64  `json:"article_ids"`
	URLs         []string `json:"urls"`
	AllPublished bool     `json:"all_published"`
	Engines      []string `json:"engines"`
	Mode         string   `json:"mode"`
	Force        bool     `json:"force"`
}

// resolveSubmitTargets 解析文章 ID、URL 或全部已发布文章为待提交目标，并按 URL 去重。
func (s *Server) resolveSubmitTargets(req submissionSubmitReq) ([]submitter.Target, error) {
	seen := make(map[string]bool)
	targets := make([]submitter.Target, 0)
	add := func(t submitter.Target) {
		if !seen[t.URL] && validSubmitURL(t.URL) {
			seen[t.URL] = true
			targets = append(targets, t)
		}
	}
	site := s.st.StringSetting("site.url", "")
	if req.AllPublished {
		if !validSubmitURL(site) {
			return nil, errors.New("请先配置站点地址 site_url，才能提交已发布文章")
		}
		arts, err := s.st.AllPublishedArticles()
		if err != nil {
			return nil, err
		}
		for i := range arts {
			add(submitter.Target{URL: articleBlogURL(site, &arts[i]), ArticleID: arts[i].ID, UpdatedAt: arts[i].UpdatedAt})
		}
	}
	for _, id := range req.ArticleIDs {
		if id <= 0 {
			continue
		}
		a, err := s.st.GetArticle(id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if a.Status != "published" || !validSubmitURL(site) {
			continue
		}
		add(submitter.Target{URL: articleBlogURL(site, &a.Article), ArticleID: a.ID, UpdatedAt: a.UpdatedAt})
	}
	for _, raw := range req.URLs {
		u := strings.TrimSpace(raw)
		if validSubmitURL(u) {
			add(submitter.Target{URL: u})
		}
	}
	if len(targets) > 10000 {
		return nil, errors.New("单次提交 URL 数不能超过 10000")
	}
	return targets, nil
}

func (s *Server) resolveSubmitEngines(requested []string, requireConfigured bool) ([]string, error) {
	configs := submitter.LoadEngineConfigs(s.st)
	if len(requested) == 0 {
		return submitter.ActiveSubmitEngines(s.st), nil
	}
	seen := make(map[string]bool)
	out := make([]string, 0, len(requested))
	for _, raw := range requested {
		id := strings.TrimSpace(raw)
		if !submitter.SupportsServerSubmit(id) {
			return nil, errors.New("不支持的提交引擎：" + id)
		}
		if requireConfigured && !submitter.IsConfigured(id, configs[id]) {
			return nil, errors.New("引擎未配置凭据：" + id)
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

func (s *Server) handleSubmitSubmissions(w http.ResponseWriter, r *http.Request) {
	var req submissionSubmitReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.ArticleIDs) == 0 && len(req.URLs) == 0 && !req.AllPublished {
		writeError(w, http.StatusBadRequest, "请至少提供 article_ids、urls 或 all_published", "bad_request")
		return
	}
	targets, err := s.resolveSubmitTargets(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "bad_request")
		return
	}
	if len(targets) == 0 {
		writeError(w, http.StatusBadRequest, "没有可提交的已发布 URL", "no_targets")
		return
	}
	engines, err := s.resolveSubmitEngines(req.Engines, true)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "bad_request")
		return
	}
	if len(engines) == 0 {
		writeError(w, http.StatusBadRequest, "没有已启用且已配置的提交引擎", "no_engines")
		return
	}
	mode := strings.TrimSpace(req.Mode)
	if mode == "" {
		mode = "manual"
	}
	if mode != "auto" && mode != "manual" && mode != "scheduled" {
		writeError(w, http.StatusBadRequest, "提交方式仅支持 auto、manual、scheduled", "invalid_mode")
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"mode": mode, "engines": engines, "targets": len(targets), "force": req.Force,
	})
	jobID, err := s.st.CreateJob("submit", "pending", "", string(payload))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "创建提交任务失败", "internal_error")
		return
	}
	go s.runner().Run(s.baseCtx, submitter.RunOptions{
		JobID: jobID, Engines: engines, Targets: targets, Mode: mode, Force: req.Force,
	})
	writeJSON(w, http.StatusOK, map[string]any{"job_id": jobID})
}

func (s *Server) handleGetSubmissionJob(w http.ResponseWriter, r *http.Request) {
	s.handleGetJob(w, r)
}

func (s *Server) handleTestSubmissionEngine(w http.ResponseWriter, r *http.Request) {
	engineID := strings.TrimSpace(chi.URLParam(r, "engine"))
	if !submitter.KnownEngine(engineID) {
		writeError(w, http.StatusBadRequest, "未知的提交引擎："+engineID, "invalid_engine")
		return
	}
	if engineID == submitter.EngineBaiduJS {
		writeError(w, http.StatusBadRequest, "百度自动推送 JS 为页面端行为，由百度蜘蛛访问文章页时触发，不支持服务端连通测试", "test_unsupported")
		return
	}
	site := strings.TrimRight(strings.TrimSpace(s.st.StringSetting("site.url", "")), "/")
	if !validSubmitURL(site) {
		writeError(w, http.StatusBadRequest, "请先在站点设置中配置 site_url", "site_url_required")
		return
	}
	configs := submitter.LoadEngineConfigs(s.st)
	cfg := configs[engineID]
	if !submitter.IsConfigured(engineID, cfg) {
		writeError(w, http.StatusBadRequest, "引擎尚未配置凭据："+engineID, "engine_not_configured")
		return
	}
	homepage := site + "/"
	start := time.Now()
	res, err := submitter.Submit(r.Context(), engineID, cfg, []string{homepage})
	latency := time.Since(start).Milliseconds()

	entry := &store.SubmissionLog{
		Engine: engineID, URL: homepage, Mode: "test",
		Status: "failed", HTTPStatus: res.HTTPStatus, ResponseJSON: res.ResponseJSON, Message: res.Message,
	}
	if err != nil {
		entry.Message = err.Error()
	} else {
		entry.Status = "success"
		entry.SubmittedCount = res.SubmittedCount
	}
	_ = s.st.InsertSubmissionLog(entry)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          err == nil,
		"engine":      engineID,
		"http_status": res.HTTPStatus,
		"message":     entry.Message,
		"latency_ms":  latency,
	})
}

func (s *Server) handleSubmissionOverview(w http.ResponseWriter, r *http.Request) {
	rp, ok := s.parseStatsRange(w, r)
	if !ok {
		return
	}
	resp, err := s.statsService().Submissions(r.Context(), rp)
	if err != nil {
		s.logger.Error("submission overview query failed", "error", err.Error())
		writeError(w, http.StatusInternalServerError, "查询提交概览失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSubmissionLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := store.SubmissionLogQuery{
		Engine:   strings.TrimSpace(q.Get("engine")),
		Status:   strings.TrimSpace(q.Get("status")),
		Page:     parsePageInt(q.Get("page")),
		PageSize: parsePageInt(q.Get("page_size")),
	}
	if q.Get("range") != "" || q.Get("from") != "" || q.Get("to") != "" {
		rp, ok := s.parseStatsRange(w, r)
		if !ok {
			return
		}
		query.Start, query.End = rp.Start, rp.End
	}
	items, total, err := s.st.ListSubmissionLogs(query)
	if err != nil {
		s.logger.Error("submission logs query failed", "error", err.Error())
		writeError(w, http.StatusInternalServerError, "查询提交记录失败", "internal_error")
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, l := range items {
		var articleID *int64
		if l.ArticleID.Valid {
			v := l.ArticleID.Int64
			articleID = &v
		}
		out = append(out, map[string]any{
			"id": l.ID, "ts": timeStr(l.CreatedAt), "engine": l.Engine, "url": l.URL,
			"article_id": articleID, "mode": l.Mode, "status": l.Status,
			"http_status": l.HTTPStatus, "message": l.Message,
		})
	}
	page, pageSize := parsePage(query.Page, query.PageSize)
	writeJSON(w, http.StatusOK, map[string]any{
		"items": out, "total": total, "page": page, "page_size": pageSize,
	})
}

func parsePageInt(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	return n
}
