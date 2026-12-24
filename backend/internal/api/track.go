package api

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
	"github.com/Mr-losfer/polaris-geo/backend/internal/tracker"
)

// gifPixels is a 43-byte 1x1 transparent GIF.
var gifPixels = []byte{
	0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00, 0x01, 0x00, 0x80, 0x00,
	0x00, 0x00, 0x00, 0x00, 0xff, 0xff, 0xff, 0x21, 0xf9, 0x04, 0x01, 0x00,
	0x00, 0x00, 0x00, 0x2c, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00,
	0x00, 0x02, 0x02, 0x44, 0x01, 0x00, 0x3b,
}

type visitInput struct {
	Ts        int64
	Event     string
	Path      string
	Title     string
	Referer   string
	VisitorID string
	SessionID string
	UA        string
	Country   string
	MetaJSON  string
	UTMSource string
	ArticleID int64
	LinkID    int64
}

func truncateStr(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max]
}

func pathFromAnyURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	p := u.Path
	if p == "" {
		return ""
	}
	return p
}

// resolveArticleByPath maps /blog/<slug> (or a full URL containing it) to an article ID.
func (s *Server) resolveArticleByPath(p string) int64 {
	if p == "" {
		return 0
	}
	if strings.Contains(p, "://") {
		p = pathFromAnyURL(p)
	}
	if !strings.HasPrefix(p, "/blog/") {
		return 0
	}
	slug := strings.TrimPrefix(p, "/blog/")
	slug = strings.Trim(slug, "/")
	if slug == "" || strings.Contains(slug, "/") {
		return 0
	}
	slug, err := url.PathUnescape(slug)
	if err != nil {
		return 0
	}
	art, err := s.st.FindArticleBySlug(slug)
	if err != nil {
		return 0
	}
	return art.ID
}

func (s *Server) resolveLinkByPath(p string) int64 {
	if p == "" {
		return 0
	}
	if strings.Contains(p, "://") {
		p = pathFromAnyURL(p)
	}
	var slug string
	switch {
	case strings.HasPrefix(p, "/go/"):
		slug = strings.TrimPrefix(p, "/go/")
	case strings.HasPrefix(p, "/r/"):
		slug = strings.TrimPrefix(p, "/r/")
	default:
		return 0
	}
	slug = strings.Trim(slug, "/")
	if slug == "" || strings.Contains(slug, "/") {
		return 0
	}
	l, err := s.st.GetLinkBySlug(slug)
	if err != nil {
		return 0
	}
	return l.ID
}

func (s *Server) siteHost(r *http.Request) string {
	if raw := strings.TrimSpace(s.st.StringSetting("site.url", "")); raw != "" {
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
			return u.Hostname()
		}
	}
	host := r.Host
	if h, _, err := splitHostPortSafe(host); err == nil {
		host = h
	}
	return host
}

func splitHostPortSafe(host string) (string, string, error) {
	if !strings.Contains(host, ":") {
		return host, "", nil
	}
	u, err := url.Parse("http://" + host)
	if err != nil {
		return host, "", err
	}
	return u.Hostname(), u.Port(), nil
}

// recordVisit classifies and stores a visit unless tracking is disabled or UA is a bot.
func (s *Server) recordVisit(r *http.Request, in visitInput) {
	if !s.st.BoolSetting("site.tracking_enabled", true) {
		return
	}
	ua := in.UA
	if ua == "" {
		ua = r.UserAgent()
	}
	if tracker.IsBotUA(ua) {
		return
	}
	if in.Event == "" {
		in.Event = "pageview"
	}
	if in.Event != "pageview" && in.Event != "click" && in.Event != "conversion" {
		in.Event = "pageview"
	}
	if in.Ts == 0 {
		in.Ts = time.Now().Unix()
	}
	if in.Path == "" {
		in.Path = "/"
	}
	utm := in.UTMSource
	if utm == "" {
		if idx := strings.Index(in.Path, "?"); idx >= 0 {
			if vals, err := url.ParseQuery(in.Path[idx+1:]); err == nil {
				utm = vals.Get("utm_source")
			}
		}
	}
	info := tracker.Classify(in.Referer, ua, utm, s.siteHost(r))
	if info.Bot {
		return
	}
	ipHash := tracker.HashIP(s.clientIP(r), s.cfg.Secret)

	articleID := in.ArticleID
	if articleID <= 0 {
		articleID = s.resolveArticleByPath(in.Path)
		if articleID == 0 && in.Referer != "" {
			articleID = s.resolveArticleByPath(in.Referer)
		}
	}
	linkID := in.LinkID
	if linkID <= 0 {
		linkID = s.resolveLinkByPath(in.Path)
	}

	country := in.Country
	if country == "" {
		country = r.Header.Get("CF-IPCountry")
	}

	v := &store.Visit{
		Ts:        in.Ts,
		Event:     in.Event,
		Path:      truncateStr(in.Path, 512),
		Title:     truncateStr(in.Title, 300),
		Referer:   truncateStr(in.Referer, 1024),
		Source:    info.Source,
		Engine:    truncateStr(info.Engine, 128),
		Device:    info.Device,
		VisitorID: truncateStr(in.VisitorID, 64),
		SessionID: truncateStr(in.SessionID, 64),
		IPHash:    ipHash,
		UA:        truncateStr(ua, 512),
		Country:   truncateStr(strings.ToUpper(strings.TrimSpace(country)), 8),
		MetaJSON:  truncateStr(in.MetaJSON, 2048),
	}
	if articleID > 0 {
		v.ArticleID = sql.NullInt64{Int64: articleID, Valid: true}
	}
	if linkID > 0 {
		v.LinkID = sql.NullInt64{Int64: linkID, Valid: true}
	}
	if err := s.st.InsertVisit(v); err != nil {
		s.logger.Warn("insert visit failed", "error", err.Error())
	}
}

func jsonStr(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func jsonInt(m map[string]any, key string) int64 {
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch t := v.(type) {
	case float64:
		return int64(t)
	case int64:
		return t
	case int:
		return int64(t)
	case string:
		var n int64
		for _, ch := range strings.TrimSpace(t) {
			if ch < '0' || ch > '9' {
				return 0
			}
			n = n*10 + int64(ch-'0')
		}
		return n
	default:
		return 0
	}
}

func (s *Server) handleTrack(w http.ResponseWriter, r *http.Request) {
	if !s.trackLimit.Allow(s.clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "请求过于频繁，请稍后再试", "rate_limited")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 16*1024))
	if err != nil || len(raw) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil || payload == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	event := jsonStr(payload, "event")
	if event == "" {
		event = "pageview"
	}
	path := jsonStr(payload, "path")
	referer := jsonStr(payload, "referer")
	if referer == "" {
		referer = r.Referer()
	}
	utmSource := jsonStr(payload, "utm_source")
	if utmSource == "" {
		utmSource = jsonStr(payload, "utm")
	}
	meta := map[string]any{}
	if screen := jsonStr(payload, "screen"); screen != "" {
		meta["screen"] = truncateStr(screen, 32)
	}
	if lang := jsonStr(payload, "language"); lang != "" {
		meta["language"] = truncateStr(lang, 32)
	}
	if utmSource != "" {
		meta["utm_source"] = truncateStr(utmSource, 128)
	}
	if extra, ok := payload["meta"].(map[string]any); ok {
		for k, v := range extra {
			if _, exists := meta[k]; !exists {
				meta[k] = v
			}
		}
	}
	metaJSON := ""
	if len(meta) > 0 {
		if b, merr := json.Marshal(meta); merr == nil {
			metaJSON = string(b)
		}
	}
	s.recordVisit(r, visitInput{
		Ts:        time.Now().Unix(),
		Event:     event,
		Path:      path,
		Title:     jsonStr(payload, "title"),
		Referer:   referer,
		VisitorID: jsonStr(payload, "visitor_id"),
		SessionID: jsonStr(payload, "session_id"),
		MetaJSON:  metaJSON,
		UTMSource: utmSource,
		ArticleID: jsonInt(payload, "article_id"),
		LinkID:    jsonInt(payload, "link_id"),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePxGif(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if !s.trackLimit.Allow(ip) {
		writeError(w, http.StatusTooManyRequests, "请求过于频繁，请稍后再试", "rate_limited")
		return
	}
	q := r.URL.Query()
	event := strings.TrimSpace(q.Get("e"))
	if event == "" {
		event = "pageview"
	}
	path := strings.TrimSpace(q.Get("p"))
	if path == "" {
		path = "/"
	}
	s.recordVisit(r, visitInput{
		Ts:        time.Now().Unix(),
		Event:     event,
		Path:      path,
		Title:     q.Get("t"),
		Referer:   r.Referer(),
		VisitorID: q.Get("vid"),
		UTMSource: q.Get("utm_source"),
	})
	w.Header().Set("Content-Type", "image/gif")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Content-Length", "43")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(gifPixels)
}
