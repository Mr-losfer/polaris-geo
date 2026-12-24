package api

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

var linkSlugPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

const slugAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

func randomSlug(n int) string {
	out := make([]byte, n)
	max := big.NewInt(int64(len(slugAlphabet)))
	for i := range out {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			out[i] = slugAlphabet[0]
			continue
		}
		out[i] = slugAlphabet[v.Int64()]
	}
	return string(out)
}

func parseExpiresAt(raw string) (sql.NullInt64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return sql.NullInt64{}, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return sql.NullInt64{Int64: t.Unix(), Valid: true}, nil
	}
	if t, err := time.Parse("2006-01-02T15:04", raw); err == nil {
		return sql.NullInt64{Int64: t.Unix(), Valid: true}, nil
	}
	loc := time.UTC
	if t, err := time.ParseInLocation("2006-01-02", raw, loc); err == nil {
		// End of day (23:59:59) so the link remains valid on that date.
		t = t.Add(24*time.Hour - time.Second)
		return sql.NullInt64{Int64: t.Unix(), Valid: true}, nil
	}
	return sql.NullInt64{}, errors.New("expires_at 格式应为 RFC3339 或 YYYY-MM-DD")
}

func validTargetURL(raw string) bool {
	return strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "/")
}

func (s *Server) handleListLinks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	page, pageSize = parsePage(page, pageSize)
	items, total, err := s.st.ListLinks(q.Get("q"), page, pageSize)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询链接失败", "internal_error")
		return
	}
	out := make([]linkDTO, 0, len(items))
	for i := range items {
		out = append(out, toLinkDTO(&items[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": out, "total": total, "page": page, "page_size": pageSize,
	})
}

type createLinkReq struct {
	Slug         string  `json:"slug"`
	TargetURL    string  `json:"target_url"`
	Title        string  `json:"title"`
	RedirectType *int    `json:"redirect_type"`
	UTMSource    string  `json:"utm_source"`
	UTMMedium    string  `json:"utm_medium"`
	UTMCampaign  string  `json:"utm_campaign"`
	ExpiresAt    *string `json:"expires_at"`
	Status       string  `json:"status"`
}

func (s *Server) handleCreateLink(w http.ResponseWriter, r *http.Request) {
	var req createLinkReq
	if !decodeJSON(w, r, &req) {
		return
	}
	target := strings.TrimSpace(req.TargetURL)
	if target == "" || !validTargetURL(target) {
		writeError(w, http.StatusBadRequest, "目标地址需为 http(s) URL 或站内路径", "invalid_target_url")
		return
	}
	slug := strings.TrimSpace(req.Slug)
	if slug != "" {
		if !linkSlugPattern.MatchString(slug) {
			writeError(w, http.StatusBadRequest, "slug 仅支持字母、数字、连字符与下划线（最多 80 字符）", "invalid_slug")
			return
		}
	} else {
		for i := 0; i < 20; i++ {
			cand := randomSlug(6)
			if exists, err := s.st.LinkSlugExists(cand, 0); err == nil && !exists {
				slug = cand
				break
			}
		}
		if slug == "" {
			writeError(w, http.StatusInternalServerError, "生成 slug 失败，请重试", "internal_error")
			return
		}
	}
	redirectType := 302
	if req.RedirectType != nil {
		redirectType = *req.RedirectType
	}
	if redirectType != 301 && redirectType != 302 {
		writeError(w, http.StatusBadRequest, "redirect_type 仅支持 301 或 302", "invalid_redirect_type")
		return
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "disabled" {
		writeError(w, http.StatusBadRequest, "状态仅支持 active 或 disabled", "invalid_status")
		return
	}
	var expires sql.NullInt64
	if req.ExpiresAt != nil {
		e, err := parseExpiresAt(*req.ExpiresAt)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), "invalid_expires_at")
			return
		}
		expires = e
	}
	l := &store.Link{
		Slug: slug, TargetURL: target, Title: strings.TrimSpace(req.Title), RedirectType: redirectType,
		UTMSource: strings.TrimSpace(req.UTMSource), UTMMedium: strings.TrimSpace(req.UTMMedium),
		UTMCampaign: strings.TrimSpace(req.UTMCampaign), Status: status, ExpiresAt: expires,
	}
	if err := s.st.CreateLink(l); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "slug 已被占用", "slug_exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "创建链接失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusCreated, toLinkDTO(l))
}

type updateLinkReq struct {
	Slug         *string         `json:"slug"`
	TargetURL    *string         `json:"target_url"`
	Title        *string         `json:"title"`
	RedirectType *int            `json:"redirect_type"`
	UTMSource    *string         `json:"utm_source"`
	UTMMedium    *string         `json:"utm_medium"`
	UTMCampaign  *string         `json:"utm_campaign"`
	ExpiresAt    json.RawMessage `json:"expires_at"`
	Status       *string         `json:"status"`
}

func (s *Server) handleUpdateLink(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的链接 ID", "bad_request")
		return
	}
	l, err := s.st.GetLink(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "链接不存在", "not_found")
			return
		}
		writeError(w, http.StatusInternalServerError, "读取链接失败", "internal_error")
		return
	}
	var req updateLinkReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Slug != nil {
		slug := strings.TrimSpace(*req.Slug)
		if !linkSlugPattern.MatchString(slug) {
			writeError(w, http.StatusBadRequest, "slug 仅支持字母、数字、连字符与下划线（最多 80 字符）", "invalid_slug")
			return
		}
		l.Slug = slug
	}
	if req.TargetURL != nil {
		target := strings.TrimSpace(*req.TargetURL)
		if !validTargetURL(target) {
			writeError(w, http.StatusBadRequest, "目标地址需为 http(s) URL 或站内路径", "invalid_target_url")
			return
		}
		l.TargetURL = target
	}
	if req.Title != nil {
		l.Title = strings.TrimSpace(*req.Title)
	}
	if req.RedirectType != nil {
		if *req.RedirectType != 301 && *req.RedirectType != 302 {
			writeError(w, http.StatusBadRequest, "redirect_type 仅支持 301 或 302", "invalid_redirect_type")
			return
		}
		l.RedirectType = *req.RedirectType
	}
	if req.UTMSource != nil {
		l.UTMSource = strings.TrimSpace(*req.UTMSource)
	}
	if req.UTMMedium != nil {
		l.UTMMedium = strings.TrimSpace(*req.UTMMedium)
	}
	if req.UTMCampaign != nil {
		l.UTMCampaign = strings.TrimSpace(*req.UTMCampaign)
	}
	if req.Status != nil {
		if *req.Status != "active" && *req.Status != "disabled" {
			writeError(w, http.StatusBadRequest, "状态仅支持 active 或 disabled", "invalid_status")
			return
		}
		l.Status = *req.Status
	}
	if len(req.ExpiresAt) > 0 {
		raw := strings.TrimSpace(string(req.ExpiresAt))
		if raw == "null" {
			l.ExpiresAt = sql.NullInt64{}
		} else {
			var str string
			if err := json.Unmarshal(req.ExpiresAt, &str); err != nil {
				writeError(w, http.StatusBadRequest, "expires_at 格式无效", "invalid_expires_at")
				return
			}
			e, perr := parseExpiresAt(str)
			if perr != nil {
				writeError(w, http.StatusBadRequest, perr.Error(), "invalid_expires_at")
				return
			}
			l.ExpiresAt = e
		}
	}
	if err := s.st.UpdateLink(l); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "slug 已被占用", "slug_exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "更新链接失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, toLinkDTO(l))
}

func (s *Server) handleDeleteLink(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的链接 ID", "bad_request")
		return
	}
	if err := s.st.DeleteLink(id); err != nil {
		writeError(w, http.StatusInternalServerError, "删除链接失败", "internal_error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
