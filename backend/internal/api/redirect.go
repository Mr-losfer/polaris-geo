package api

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
	"github.com/Mr-losfer/polaris-geo/backend/internal/tracker"
)

func (s *Server) handleRedirect(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	link, err := s.st.GetLinkBySlug(slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.writeNotFoundHTML(w, r)
			return
		}
		s.logger.Error("redirect lookup failed", "slug", slug, "error", err.Error())
		s.writeNotFoundHTML(w, r)
		return
	}
	now := time.Now().Unix()
	if link.Status != "active" || (link.ExpiresAt.Valid && link.ExpiresAt.Int64 > 0 && link.ExpiresAt.Int64 <= now) {
		s.writeNotFoundHTML(w, r)
		return
	}
	target, err := url.Parse(link.TargetURL)
	if err != nil || target.Scheme == "" && !strings.HasPrefix(link.TargetURL, "/") {
		s.writeNotFoundHTML(w, r)
		return
	}

	// Merge configured UTM params (falling back to incoming request params).
	incoming := r.URL.Query()
	q := target.Query()
	for _, kv := range [][2]string{
		{"utm_source", link.UTMSource},
		{"utm_medium", link.UTMMedium},
		{"utm_campaign", link.UTMCampaign},
	} {
		val := strings.TrimSpace(kv[1])
		if val == "" {
			val = incoming.Get(kv[0])
		}
		if val != "" {
			q.Set(kv[0], val)
		}
	}
	target.RawQuery = q.Encode()
	location := target.String()

	// Record click visit and atomically increment clicks.
	if s.st.BoolSetting("site.tracking_enabled", true) && !tracker.IsBotUA(r.UserAgent()) {
		utmSrc := incoming.Get("utm_source")
		if utmSrc == "" {
			utmSrc = link.UTMSource
		}
		articleID := s.resolveArticleByPath(r.Referer())
		s.recordVisit(r, visitInput{
			Ts:        time.Now().Unix(),
			Event:     "click",
			Path:      r.URL.Path,
			Title:     link.Title,
			Referer:   r.Referer(),
			UTMSource: utmSrc,
			ArticleID: articleID,
			LinkID:    link.ID,
		})
		if err := s.st.IncrementLinkClick(link.ID, now); err != nil {
			s.logger.Warn("increment link clicks failed", "slug", slug, "error", err.Error())
		}
	}

	status := http.StatusFound
	if link.RedirectType == 301 {
		status = http.StatusMovedPermanently
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, location, status)
}
