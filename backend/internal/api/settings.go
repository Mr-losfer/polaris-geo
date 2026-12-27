package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/ai"
)

type siteSettings struct {
	SiteName        string       `json:"site_name"`
	SiteURL         string       `json:"site_url"`
	SiteDescription string       `json:"site_description"`
	BrandName       string       `json:"brand_name"`
	BrandAliases    string       `json:"brand_aliases"`
	DefaultCTA      string       `json:"default_cta"`
	DefaultLanguage string       `json:"default_language"`
	DefaultAuthor   string       `json:"default_author"`
	DefaultTone     string       `json:"default_tone"`
	TrackingEnabled bool         `json:"tracking_enabled"`
	Timezone        string       `json:"timezone"`
	BingSiteAuth    string       `json:"bing_site_auth"`
	VerifyMeta      string       `json:"verify_meta"`
	VerifyMetas     []VerifyMeta `json:"verify_metas"`
}

func (s *Server) loadSiteSettings() siteSettings {
	verifyMeta := s.st.StringSetting("site.verify_meta", "")
	return siteSettings{
		SiteName:        s.st.StringSetting("site.name", "Polaris GEO"),
		SiteURL:         s.st.StringSetting("site.url", ""),
		SiteDescription: s.st.StringSetting("site.description", ""),
		BrandName:       s.st.StringSetting("site.brand_name", ""),
		BrandAliases:    s.st.StringSetting("site.brand_aliases", ""),
		DefaultCTA:      s.st.StringSetting("site.default_cta", ""),
		DefaultLanguage: s.st.StringSetting("site.default_language", "zh-CN"),
		DefaultAuthor:   s.st.StringSetting("site.default_author", ""),
		DefaultTone:     s.st.StringSetting("site.default_tone", "专业、克制、可验证"),
		TrackingEnabled: s.st.BoolSetting("site.tracking_enabled", true),
		Timezone:        s.st.StringSetting("site.timezone", "Asia/Shanghai"),
		BingSiteAuth:    s.st.StringSetting("site.bing_site_auth", ""),
		VerifyMeta:      verifyMeta,
		VerifyMetas:     ParseVerifyMetas(verifyMeta),
	}
}

func (s *Server) handleGetSiteSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.loadSiteSettings())
}

type siteSettingsUpdate struct {
	SiteName        *string `json:"site_name"`
	SiteURL         *string `json:"site_url"`
	SiteDescription *string `json:"site_description"`
	BrandName       *string `json:"brand_name"`
	BrandAliases    *string `json:"brand_aliases"`
	DefaultCTA      *string `json:"default_cta"`
	DefaultLanguage *string `json:"default_language"`
	DefaultAuthor   *string `json:"default_author"`
	DefaultTone     *string `json:"default_tone"`
	TrackingEnabled *bool   `json:"tracking_enabled"`
	Timezone        *string `json:"timezone"`
	BingSiteAuth    *string `json:"bing_site_auth"`
	VerifyMeta      *string `json:"verify_meta"`
}

func (s *Server) handlePutSiteSettings(w http.ResponseWriter, r *http.Request) {
	var req siteSettingsUpdate
	if !decodeJSON(w, r, &req) {
		return
	}
	updates := map[string]string{}
	setStr := func(key string, p *string, trim bool) {
		if p == nil {
			return
		}
		v := *p
		if trim {
			v = strings.TrimSpace(v)
		}
		updates[key] = v
	}
	setStr("site.name", req.SiteName, true)
	if req.SiteName != nil && strings.TrimSpace(*req.SiteName) == "" {
		writeError(w, http.StatusBadRequest, "站点名称不能为空", "invalid_site_name")
		return
	}
	if req.SiteURL != nil {
		updates["site.url"] = strings.TrimRight(strings.TrimSpace(*req.SiteURL), "/")
	}
	setStr("site.description", req.SiteDescription, true)
	setStr("site.brand_name", req.BrandName, true)
	setStr("site.brand_aliases", req.BrandAliases, true)
	setStr("site.default_cta", req.DefaultCTA, true)
	setStr("site.default_language", req.DefaultLanguage, true)
	setStr("site.default_author", req.DefaultAuthor, true)
	setStr("site.default_tone", req.DefaultTone, true)
	if req.DefaultLanguage != nil && strings.TrimSpace(*req.DefaultLanguage) == "" {
		writeError(w, http.StatusBadRequest, "默认语言不能为空", "invalid_language")
		return
	}
	if req.TrackingEnabled != nil {
		if *req.TrackingEnabled {
			updates["site.tracking_enabled"] = "true"
		} else {
			updates["site.tracking_enabled"] = "false"
		}
	}
	if req.Timezone != nil {
		tz := strings.TrimSpace(*req.Timezone)
		if tz == "" {
			tz = "Asia/Shanghai"
		}
		if _, err := time.LoadLocation(tz); err != nil {
			writeError(w, http.StatusBadRequest, "无效的时区标识："+tz, "invalid_timezone")
			return
		}
		updates["site.timezone"] = tz
	}
	if req.BingSiteAuth != nil {
		if len(*req.BingSiteAuth) > 8192 {
			writeError(w, http.StatusBadRequest, "Bing 站长验证 XML 内容不能超过 8192 字节", "invalid_bing_site_auth")
			return
		}
		updates["site.bing_site_auth"] = *req.BingSiteAuth
	}
	if req.VerifyMeta != nil {
		if len(*req.VerifyMeta) > 4096 {
			writeError(w, http.StatusBadRequest, "站长验证标签内容不能超过 4096 字节", "invalid_verify_meta")
			return
		}
		updates["site.verify_meta"] = *req.VerifyMeta
	}
	if err := s.st.SetSettings(updates); err != nil {
		writeError(w, http.StatusInternalServerError, "保存站点设置失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, s.loadSiteSettings())
}

type aiSettingsResponse struct {
	BaseURL      string  `json:"base_url"`
	APIKey       string  `json:"api_key"`
	HasKey       bool    `json:"has_key"`
	Model        string  `json:"model"`
	Temperature  float64 `json:"temperature"`
	MaxTokens    int     `json:"max_tokens"`
	SystemPrompt string  `json:"system_prompt"`
	Enabled      bool    `json:"enabled"`
}

func (s *Server) handleGetAISettings(w http.ResponseWriter, r *http.Request) {
	plainKey := s.st.EncryptedSetting("ai.api_key")
	writeJSON(w, http.StatusOK, aiSettingsResponse{
		BaseURL:      s.st.StringSetting("ai.base_url", "https://api.openai.com/v1"),
		APIKey:       maskSecret(plainKey),
		HasKey:       plainKey != "",
		Model:        s.st.StringSetting("ai.model", "gpt-4o-mini"),
		Temperature:  s.st.FloatSetting("ai.temperature", 0.7),
		MaxTokens:    s.st.IntSetting("ai.max_tokens", 16384),
		SystemPrompt: s.st.StringSetting("ai.system_prompt", ""),
		Enabled:      s.st.BoolSetting("ai.enabled", true),
	})
}

type aiSettingsUpdate struct {
	BaseURL      *string  `json:"base_url"`
	APIKey       *string  `json:"api_key"`
	Model        *string  `json:"model"`
	Temperature  *float64 `json:"temperature"`
	MaxTokens    *int     `json:"max_tokens"`
	SystemPrompt *string  `json:"system_prompt"`
	Enabled      *bool    `json:"enabled"`
}

func (s *Server) handlePutAISettings(w http.ResponseWriter, r *http.Request) {
	var req aiSettingsUpdate
	if !decodeJSON(w, r, &req) {
		return
	}
	updates := map[string]string{}
	if req.BaseURL != nil {
		updates["ai.base_url"] = ai.NormalizeBaseURL(strings.TrimSpace(*req.BaseURL))
	}
	if req.Model != nil {
		updates["ai.model"] = strings.TrimSpace(*req.Model)
	}
	if req.Temperature != nil {
		if *req.Temperature < 0 || *req.Temperature > 2 {
			writeError(w, http.StatusBadRequest, "temperature 需在 0–2 之间", "invalid_temperature")
			return
		}
		updates["ai.temperature"] = trimFloat(*req.Temperature)
	}
	if req.MaxTokens != nil {
		if *req.MaxTokens < 1 || *req.MaxTokens > 128000 {
			writeError(w, http.StatusBadRequest, "max_tokens 需在 1–128000 之间", "invalid_max_tokens")
			return
		}
		updates["ai.max_tokens"] = itoa(*req.MaxTokens)
	}
	if req.SystemPrompt != nil {
		updates["ai.system_prompt"] = *req.SystemPrompt
	}
	if req.Enabled != nil {
		if *req.Enabled {
			updates["ai.enabled"] = "true"
		} else {
			updates["ai.enabled"] = "false"
		}
	}
	if err := s.st.SetSettings(updates); err != nil {
		writeError(w, http.StatusInternalServerError, "保存 AI 设置失败", "internal_error")
		return
	}
	if req.APIKey != nil {
		current := s.st.EncryptedSetting("ai.api_key")
		in := strings.TrimSpace(*req.APIKey)
		if !keepSecretInput(in, current) {
			if err := s.st.SetEncryptedSetting("ai.api_key", in); err != nil {
				writeError(w, http.StatusInternalServerError, "保存 API Key 失败", "internal_error")
				return
			}
		}
	}
	s.handleGetAISettings(w, r)
}

type updateSettingsResponse struct {
	Repo      string `json:"repo"`
	Token     string `json:"token"`
	HasToken  bool   `json:"has_token"`
	AutoCheck bool   `json:"auto_check"`
	Channel   string `json:"channel"`
}

func (s *Server) handleGetUpdateSettings(w http.ResponseWriter, r *http.Request) {
	token := s.st.EncryptedSetting("update.token")
	writeJSON(w, http.StatusOK, updateSettingsResponse{
		Repo:      s.st.StringSetting("update.repo", s.cfg.GithubRepo),
		Token:     maskSecret(token),
		HasToken:  token != "",
		AutoCheck: s.st.BoolSetting("update.auto_check", true),
		Channel:   s.st.StringSetting("update.channel", "stable"),
	})
}

type updateSettingsUpdate struct {
	Repo      *string `json:"repo"`
	Token     *string `json:"token"`
	AutoCheck *bool   `json:"auto_check"`
	Channel   *string `json:"channel"`
}

func (s *Server) handlePutUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req updateSettingsUpdate
	if !decodeJSON(w, r, &req) {
		return
	}
	updates := map[string]string{}
	if req.Repo != nil {
		repo := strings.TrimSpace(*req.Repo)
		parts := strings.Split(repo, "/")
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" ||
			strings.ContainsAny(repo, " \t\n") {
			writeError(w, http.StatusBadRequest, "仓库格式应为 owner/repo", "invalid_repo")
			return
		}
		updates["update.repo"] = repo
	}
	if req.AutoCheck != nil {
		if *req.AutoCheck {
			updates["update.auto_check"] = "true"
		} else {
			updates["update.auto_check"] = "false"
		}
	}
	if req.Channel != nil {
		ch := strings.TrimSpace(*req.Channel)
		if ch == "" {
			ch = "stable"
		}
		if ch != "stable" && ch != "prerelease" {
			writeError(w, http.StatusBadRequest, "更新通道仅支持 stable 或 prerelease", "invalid_channel")
			return
		}
		updates["update.channel"] = ch
	}
	if err := s.st.SetSettings(updates); err != nil {
		writeError(w, http.StatusInternalServerError, "保存更新设置失败", "internal_error")
		return
	}
	if req.Token != nil {
		current := s.st.EncryptedSetting("update.token")
		in := strings.TrimSpace(*req.Token)
		if !keepSecretInput(in, current) {
			if err := s.st.SetEncryptedSetting("update.token", in); err != nil {
				writeError(w, http.StatusInternalServerError, "保存 Token 失败", "internal_error")
				return
			}
		}
	}
	s.handleGetUpdateSettings(w, r)
}

type aiTestReq struct {
	BaseURL string `json:"base_url"`
	APIKey  string `json:"api_key"`
	Model   string `json:"model"`
}

func (s *Server) handleAITest(w http.ResponseWriter, r *http.Request) {
	var req aiTestReq
	if r.Body != nil && r.ContentLength != 0 {
		if !decodeJSON(w, r, &req) {
			return
		}
	}
	storedBase := s.st.StringSetting("ai.base_url", "https://api.openai.com/v1")
	storedKey := s.st.EncryptedSetting("ai.api_key")
	storedModel := s.st.StringSetting("ai.model", "gpt-4o-mini")

	baseURL := strings.TrimSpace(req.BaseURL)
	if baseURL == "" {
		baseURL = storedBase
	}
	apiKey := storedKey
	inKey := strings.TrimSpace(req.APIKey)
	if inKey != "" && !keepSecretInput(inKey, storedKey) {
		apiKey = inKey
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = storedModel
	}
	_ = model

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	start := time.Now()
	client := ai.NewClient(baseURL, apiKey)
	models, err := client.ListModels(ctx)
	latency := time.Since(start).Milliseconds()
	if models == nil {
		models = []string{}
	}
	resp := map[string]any{
		"ok":         err == nil,
		"latency_ms": latency,
		"models":     models,
	}
	if err != nil {
		resp["message"] = "连接失败：" + err.Error()
	} else {
		resp["message"] = "连接成功，获取到 " + itoa(len(models)) + " 个模型"
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAIModels(w http.ResponseWriter, r *http.Request) {
	baseURL := s.st.StringSetting("ai.base_url", "https://api.openai.com/v1")
	apiKey := s.st.EncryptedSetting("ai.api_key")
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	models, err := ai.NewClient(baseURL, apiKey).ListModels(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, "获取模型列表失败："+err.Error(), "ai_error")
		return
	}
	if models == nil {
		models = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}
