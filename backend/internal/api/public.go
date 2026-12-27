package api

import (
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Mr-losfer/polaris-geo/backend/internal/ai"
	"github.com/Mr-losfer/polaris-geo/backend/internal/stats"
	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
	"github.com/Mr-losfer/polaris-geo/backend/internal/submitter"
)

func requestScheme(r *http.Request, trustProxy bool) string {
	if r.TLS != nil {
		return "https"
	}
	if trustProxy {
		if xf := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); xf != "" {
			first := strings.ToLower(strings.TrimSpace(strings.Split(xf, ",")[0]))
			if first == "http" || first == "https" {
				return first
			}
		}
	}
	return "http"
}

// siteBaseURL returns the absolute site origin: settings site.url, or derived from request Host.
func (s *Server) siteBaseURL(r *http.Request, site siteSettings) string {
	if u := strings.TrimRight(strings.TrimSpace(site.SiteURL), "/"); u != "" {
		return u
	}
	return requestScheme(r, s.cfg.TrustProxy) + "://" + r.Host
}

func (s *Server) writeNotFoundHTML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.WriteHeader(http.StatusNotFound)
	_ = notFoundTmpl.Execute(w, nil)
}

func (s *Server) handleTJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(tjsContent))
}

// handleIndexNowKey 公开托管当前 IndexNow key 文件：GET /<key>.txt。
func (s *Server) handleIndexNowKey(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(s.st.StringSetting(submitter.KeyIndexNowKey, ""))
	if key == "" || r.URL.Path != "/"+key+".txt" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found"))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(key))
}

// handleIndexNowFixed 公开托管固定路径 IndexNow 验证文件：GET /indexnow.txt 与 /indexnow-key.txt。
func (s *Server) handleIndexNowFixed(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(s.st.StringSetting(submitter.KeyIndexNowKey, ""))
	if key == "" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found"))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(key))
}

// handleBingSiteAuth 托管 Bing 站长验证文件：GET /BingSiteAuth.xml。
func (s *Server) handleBingSiteAuth(w http.ResponseWriter, r *http.Request) {
	content := s.st.StringSetting("site.bing_site_auth", "")
	if strings.TrimSpace(content) == "" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found"))
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(content))
}

const defaultHomeDescription = "面向 GEO 与 SEO 的内容增长平台：以结构化、可验证的内容，让搜索引擎与 AI 更准确地理解你的品牌。"

func truncateRunesPlain(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if max <= 0 || len(r) <= max {
		return string(r)
	}
	return string(r[:max])
}

// handleHome 渲染公开首页（SSR，不加载管理后台 SPA）。
func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	site := s.loadSiteSettings()
	base := s.siteBaseURL(r, site)
	siteName := strings.TrimSpace(site.SiteName)
	if siteName == "" {
		siteName = "Polaris GEO"
	}
	lang := strings.TrimSpace(site.DefaultLanguage)
	if lang == "" {
		lang = "zh-CN"
	}
	desc := strings.TrimSpace(site.SiteDescription)
	metaDesc := desc
	if metaDesc == "" {
		metaDesc = defaultHomeDescription
	}
	title := siteName
	if desc != "" {
		title = siteName + " — " + truncateRunesPlain(desc, 60)
	}
	brand := strings.TrimSpace(site.BrandName)
	if brand == "" {
		brand = siteName
	}
	canonical := base + "/"
	loc := stats.LoadLocation(site.Timezone)

	items := make([]homeArticleItem, 0, 12)
	if arts, err := s.st.LatestPublishedArticles(12); err != nil {
		s.logger.Error("home latest articles query failed", "error", err.Error())
	} else {
		for _, a := range arts {
			excerpt := strings.TrimSpace(a.Excerpt)
			if excerpt == "" {
				excerpt = strings.TrimSpace(a.MetaDescription)
			}
			if excerpt == "" {
				excerpt = ai.PlainExcerpt(a.ContentMD, 120)
			}
			excerpt = ai.TruncateRunes(excerpt, 120)
			pub := a.CreatedAt
			if a.PublishedAt.Valid && a.PublishedAt.Int64 > 0 {
				pub = a.PublishedAt.Int64
			}
			reading := a.ReadingMinutes
			if reading <= 0 {
				_, cjk, latin := ai.CountWords(a.ContentMD)
				reading = ai.ReadingMinutes(cjk, latin)
			}
			if reading <= 0 {
				reading = 1
			}
			items = append(items, homeArticleItem{
				Title:          a.Title,
				URL:            "/blog/" + url.PathEscape(a.Slug),
				Excerpt:        excerpt,
				Date:           time.Unix(pub, 0).In(loc).Format("2006-01-02"),
				ReadingMinutes: reading,
			})
		}
	}

	schema := map[string]any{
		"@context": "https://schema.org",
		"@graph": []any{
			map[string]any{
				"@type":       "WebSite",
				"@id":         canonical + "#website",
				"name":        siteName,
				"url":         canonical,
				"description": metaDesc,
				"inLanguage":  lang,
			},
			map[string]any{
				"@type":       "Organization",
				"@id":         canonical + "#organization",
				"name":        brand,
				"url":         canonical,
				"description": metaDesc,
			},
			map[string]any{
				"@type":       "WebPage",
				"@id":         canonical + "#webpage",
				"name":        title,
				"url":         canonical,
				"description": metaDesc,
				"isPartOf":    map[string]any{"@id": canonical + "#website"},
			},
		},
	}
	schemaBytes, err := json.Marshal(schema)
	if err != nil {
		s.logger.Error("home schema marshal failed", "error", err.Error())
		schemaBytes = []byte(`{"@context":"https://schema.org","@graph":[]}`)
	}

	data := homePageData{
		Lang:            lang,
		Title:           title,
		SiteName:        siteName,
		MetaDescription: metaDesc,
		SiteDescription: desc,
		HeroDescription: metaDesc,
		Canonical:       canonical,
		LLMsURL:         base + "/llms.txt",
		SchemaJS:        template.JS(schemaBytes),
		Articles:        items,
		CurrentYear:     time.Now().In(loc).Year(),
		TrackingEnabled: site.TrackingEnabled,
		CSS:             template.CSS(homeCSS),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=120")
	w.WriteHeader(http.StatusOK)
	if err := homeTmpl.Execute(w, data); err != nil {
		s.logger.Error("render home page failed", "error", err.Error())
	}
}

func (s *Server) handleBlog(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	if slug == "" {
		s.writeNotFoundHTML(w, r)
		return
	}
	art, err := s.st.GetPublishedArticleBySlug(slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.writeNotFoundHTML(w, r)
			return
		}
		s.logger.Error("blog page load failed", "slug", slug, "error", err.Error())
		s.writeNotFoundHTML(w, r)
		return
	}
	site := s.loadSiteSettings()
	base := s.siteBaseURL(r, site)
	siteName := strings.TrimSpace(site.SiteName)
	if siteName == "" {
		siteName = "Polaris GEO"
	}
	lang := strings.TrimSpace(site.DefaultLanguage)
	if lang == "" {
		lang = "zh-CN"
	}
	loc := stats.LoadLocation(site.Timezone)

	pub := art.CreatedAt
	if art.PublishedAt.Valid && art.PublishedAt.Int64 > 0 {
		pub = art.PublishedAt.Int64
	}
	updated := art.UpdatedAt
	if updated <= 0 {
		updated = pub
	}
	pubTime := time.Unix(pub, 0)
	updTime := time.Unix(updated, 0)
	publishedISO := pubTime.UTC().Format(time.RFC3339)
	updatedISO := updTime.UTC().Format(time.RFC3339)

	faq := parseFAQ(art.FAQJSON)
	schemaStr := ""
	if trimmed := strings.TrimSpace(art.SchemaJSON); trimmed != "" {
		var probe any
		if err := json.Unmarshal([]byte(trimmed), &probe); err == nil && probe != nil {
			if b, merr := json.Marshal(probe); merr == nil {
				schemaStr = string(b)
			}
		}
	}
	if schemaStr == "" {
		brand := site.BrandName
		if brand == "" {
			brand = siteName
		}
		schemaStr = ai.MarshalSchema(ai.SchemaInput{
			Title: art.Title, Description: art.MetaDescription, Slug: art.Slug, SiteURL: base,
			SiteName: siteName, Brand: brand, Author: site.DefaultAuthor, Language: lang,
			Keyword: art.Keyword, TargetURL: art.TargetURL, FAQ: faq,
			PublishedAt: pub, UpdatedAt: updated,
		})
	}

	metaDesc := strings.TrimSpace(art.MetaDescription)
	if metaDesc == "" {
		metaDesc = strings.TrimSpace(art.Excerpt)
	}
	author := strings.TrimSpace(site.DefaultAuthor)
	if author == "" {
		author = strings.TrimSpace(site.BrandName)
	}
	if author == "" {
		author = siteName
	}
	reading := art.ReadingMinutes
	if reading <= 0 {
		_, cjk, latin := ai.CountWords(art.ContentMD)
		reading = ai.ReadingMinutes(cjk, latin)
	}
	if reading <= 0 {
		reading = 1
	}
	cta := strings.TrimSpace(site.DefaultCTA)
	if cta == "" {
		cta = "想了解更多？欢迎联系我们获取针对性的建议。"
	}
	ctaURL := strings.TrimSpace(art.TargetURL)
	if ctaURL == "" {
		ctaURL = "/"
	}
	faqViews := make([]FAQView, 0, len(faq))
	for _, f := range faq {
		faqViews = append(faqViews, FAQView{Q: f.Q, A: f.A})
	}

	related := make([]blogRelatedItem, 0, 3)
	if rel, rerr := s.st.RelatedArticles(art.ID, art.Keyword, 3); rerr == nil {
		for _, a := range rel {
			excerpt := strings.TrimSpace(a.Excerpt)
			if excerpt == "" {
				excerpt = ai.PlainExcerpt(a.ContentMD, 80)
			}
			related = append(related, blogRelatedItem{
				Title:   a.Title,
				URL:     base + "/blog/" + url.PathEscape(a.Slug),
				Excerpt: ai.TruncateRunes(excerpt, 80),
			})
		}
	}

	canonical := base + "/blog/" + url.PathEscape(art.Slug)
	baiduPushJS := template.HTML("")
	if s.st.BoolSetting(submitter.EnabledKey(submitter.EngineBaiduJS), true) {
		baiduPushJS = template.HTML(baiduPushJSScript)
	}
	data := blogPageData{
		Lang:            lang,
		Title:           art.Title + " — " + siteName,
		BaiduPushJS:     baiduPushJS,
		SiteName:        siteName,
		SiteDescription: site.SiteDescription,
		MetaDescription: metaDesc,
		Canonical:       canonical,
		PublishedISO:    publishedISO,
		UpdatedISO:      updatedISO,
		PublishedDate:   pubTime.In(loc).Format("2006-01-02"),
		Author:          author,
		ReadingMinutes:  reading,
		ContentHTML:     template.HTML(art.ContentHTML),
		FAQ:             faqViews,
		SchemaJS:        template.JS(schemaStr),
		CTA:             cta,
		CTAURL:          ctaURL,
		Related:         related,
		CurrentYear:     time.Now().In(loc).Year(),
		CSS:             template.CSS(blogCSS),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.WriteHeader(http.StatusOK)
	if err := blogTmpl.Execute(w, data); err != nil {
		s.logger.Error("render blog page failed", "slug", slug, "error", err.Error())
	}
}
