package api

import (
	"bytes"
	"encoding/xml"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/ai"
)

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func singleLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func (s *Server) handleSitemap(w http.ResponseWriter, r *http.Request) {
	site := s.loadSiteSettings()
	base := s.siteBaseURL(r, site)
	arts, err := s.st.AllPublishedArticles()
	if err != nil {
		s.logger.Error("sitemap query failed", "error", err.Error())
		http.Error(w, "生成站点地图失败", http.StatusInternalServerError)
		return
	}
	homeLast := time.Now().Unix()
	var sb strings.Builder
	sb.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	sb.WriteString("<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n")
	addURL := func(loc string, lastmod int64) {
		if lastmod <= 0 {
			lastmod = homeLast
		}
		sb.WriteString("  <url>\n    <loc>")
		sb.WriteString(xmlEscape(loc))
		sb.WriteString("</loc>\n    <lastmod>")
		sb.WriteString(time.Unix(lastmod, 0).UTC().Format(time.RFC3339))
		sb.WriteString("</lastmod>\n  </url>\n")
	}
	addURL(base+"/", homeLast)
	for _, a := range arts {
		last := a.UpdatedAt
		if last <= 0 {
			last = a.CreatedAt
		}
		addURL(base+"/blog/"+a.Slug, last)
	}
	sb.WriteString("</urlset>\n")
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(sb.String()))
}

func (s *Server) handleRobots(w http.ResponseWriter, r *http.Request) {
	site := s.loadSiteSettings()
	base := s.siteBaseURL(r, site)
	body := "User-agent: *\nAllow: /\nDisallow: /api/\nDisallow: /go/\n\nSitemap: " + base + "/sitemap.xml\n"
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(body))
}

func (s *Server) handleLlms(w http.ResponseWriter, r *http.Request) {
	site := s.loadSiteSettings()
	base := s.siteBaseURL(r, site)
	siteName := strings.TrimSpace(site.SiteName)
	if siteName == "" {
		siteName = "Polaris GEO"
	}
	arts, err := s.st.LatestPublishedArticles(50)
	if err != nil {
		s.logger.Error("llms query failed", "error", err.Error())
		http.Error(w, "生成 llms.txt 失败", http.StatusInternalServerError)
		return
	}
	var sb strings.Builder
	sb.WriteString("# " + singleLine(siteName) + "\n\n")
	if desc := singleLine(site.SiteDescription); desc != "" {
		sb.WriteString("> " + desc + "\n\n")
	}
	sb.WriteString("## 站点信息\n\n")
	if brand := singleLine(site.BrandName); brand != "" {
		sb.WriteString("- 品牌：" + brand + "\n")
	}
	if aliases := singleLine(site.BrandAliases); aliases != "" {
		sb.WriteString("- 品牌别名：" + aliases + "\n")
	}
	sb.WriteString("- 站点地址：" + base + "\n")
	if lang := singleLine(site.DefaultLanguage); lang != "" {
		sb.WriteString("- 默认语言：" + lang + "\n")
	}
	sb.WriteString("\n## 最新文章\n\n")
	if len(arts) == 0 {
		sb.WriteString("暂无已发布文章。\n")
	} else {
		for _, a := range arts {
			excerpt := strings.TrimSpace(a.Excerpt)
			if excerpt == "" {
				excerpt = ai.PlainExcerpt(a.ContentMD, 120)
			}
			sb.WriteString("- [" + singleLine(a.Title) + "](" + base + "/blog/" + url.PathEscape(a.Slug) + ")：")
			sb.WriteString(singleLine(ai.TruncateRunes(excerpt, 120)) + "\n")
		}
	}
	sb.WriteString("\n## 关键链接\n\n")
	sb.WriteString("- [首页](" + base + "/)\n")
	sb.WriteString("- [站点地图](" + base + "/sitemap.xml)\n")
	sb.WriteString("- [LLMs 说明](" + base + "/llms.txt)\n")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(sb.String()))
}
