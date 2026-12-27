package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Mr-losfer/polaris-geo/backend/internal/webui"
)

func (s *Server) buildRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(s.mwRecoverer, s.mwIP, s.mwLogger, s.mwSecurityHeaders, s.mwCORS, s.mwBodyLimit)

	// Public home page (SSR).
	r.Get("/", s.handleHome)
	// Public tracking, redirects and SEO pages (not under /api).
	r.Get("/t.js", s.handleTJS)
	r.Get("/go/{slug}", s.handleRedirect)
	r.Get("/r/{slug}", s.handleRedirect)
	r.Get("/blog/{slug}", s.handleBlog)
	r.Get("/sitemap.xml", s.handleSitemap)
	r.Get("/robots.txt", s.handleRobots)
	r.Get("/llms.txt", s.handleLlms)
	// IndexNow 固定验证路径与 Bing 站长验证文件，必须在 /{file} 与 404 之前注册。
	r.Get("/indexnow.txt", s.handleIndexNowFixed)
	r.Get("/indexnow-key.txt", s.handleIndexNowFixed)
	r.Get("/BingSiteAuth.xml", s.handleBingSiteAuth)

	// Admin SPA entry and assets.
	r.Get("/admin", webui.ServeIndex)
	r.Get("/admin/*", webui.ServeIndex)

	// Legacy admin paths: 301 to /admin prefix, preserving query.
	redirectToAdmin := func(w http.ResponseWriter, req *http.Request) {
		target := "/admin" + req.URL.Path
		if req.URL.RawQuery != "" {
			target += "?" + req.URL.RawQuery
		}
		http.Redirect(w, req, target, http.StatusMovedPermanently)
	}
	r.Get("/login", redirectToAdmin)
	r.Get("/articles", redirectToAdmin)
	r.Get("/articles/*", redirectToAdmin)
	r.Get("/keywords", redirectToAdmin)
	r.Get("/links", redirectToAdmin)
	r.Get("/analytics", redirectToAdmin)
	r.Get("/submissions", redirectToAdmin)
	r.Get("/settings", redirectToAdmin)
	r.Get("/settings/*", redirectToAdmin)

	// 根路径单段文件：验证文件、IndexNow key、否则 404 HTML（静态路由优先由 chi 保证）。
	r.Get("/{file}", s.handleRootFile)
	r.Head("/{file}", s.handleRootFile)

	r.Route("/api/v1", func(api chi.Router) {
		api.NotFound(func(w http.ResponseWriter, req *http.Request) {
			writeError(w, http.StatusNotFound, "接口不存在", "not_found")
		})
		api.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
			writeError(w, http.StatusMethodNotAllowed, "请求方法不允许", "method_not_allowed")
		})

		// Public endpoints.
		api.Get("/system/status", s.handleSystemStatus)
		api.Post("/auth/setup", s.handleSetup)
		api.Post("/auth/login", s.handleLogin)
		api.Post("/track", s.handleTrack)
		api.Get("/track/px.gif", s.handlePxGif)

		// Authenticated endpoints.
		api.Group(func(pr chi.Router) {
			pr.Use(s.mwAuth)

			pr.Get("/auth/me", s.handleMe)
			pr.Post("/auth/change-password", s.handleChangePassword)

			pr.Get("/settings/site", s.handleGetSiteSettings)
			pr.Put("/settings/site", s.handlePutSiteSettings)
			pr.Get("/site/verify-files", s.handleListVerifyFiles)
			pr.Post("/site/verify-files", s.handleCreateVerifyFile)
			pr.Delete("/site/verify-files/{name}", s.handleDeleteVerifyFile)
			pr.Get("/settings/ai", s.handleGetAISettings)
			pr.Put("/settings/ai", s.handlePutAISettings)
			pr.Get("/settings/update", s.handleGetUpdateSettings)
			pr.Put("/settings/update", s.handlePutUpdateSettings)
			pr.Get("/settings/submissions", s.handleGetSubmissionSettings)
			pr.Put("/settings/submissions", s.handlePutSubmissionSettings)
			pr.Post("/ai/test", s.handleAITest)
			pr.Get("/ai/models", s.handleAIModels)

			pr.Get("/keywords", s.handleListKeywords)
			pr.Post("/keywords", s.handleCreateKeyword)
			pr.Post("/keywords/bulk", s.handleBulkKeywords)
			pr.Post("/keywords/batch-generate", s.handleBatchGenerate)
			pr.Put("/keywords/{id}", s.handleUpdateKeyword)
			pr.Delete("/keywords/{id}", s.handleDeleteKeyword)

			pr.Get("/articles", s.handleListArticles)
			pr.Post("/articles/generate", s.handleGenerateArticle)
			pr.Post("/articles/generate/async", s.handleGenerateArticleAsync)
			pr.Post("/articles/generate/stream", s.handleGenerateArticleStream)
			pr.Get("/articles/{id}", s.handleGetArticle)
			pr.Put("/articles/{id}", s.handleUpdateArticle)
			pr.Delete("/articles/{id}", s.handleDeleteArticle)
			pr.Post("/articles/{id}/publish", s.handlePublishArticle)
			pr.Post("/articles/{id}/unpublish", s.handleUnpublishArticle)
			pr.Get("/jobs/{id}", s.handleGetJob)

			pr.Get("/links", s.handleListLinks)
			pr.Post("/links", s.handleCreateLink)
			pr.Put("/links/{id}", s.handleUpdateLink)
			pr.Delete("/links/{id}", s.handleDeleteLink)

			pr.Post("/submissions/submit", s.handleSubmitSubmissions)
			pr.Get("/submissions/jobs/{id}", s.handleGetSubmissionJob)
			pr.Post("/submissions/engines/{engine}/test", s.handleTestSubmissionEngine)
			pr.Get("/submissions/overview", s.handleSubmissionOverview)
			pr.Get("/submissions/logs", s.handleSubmissionLogs)

			pr.Get("/dashboard/overview", s.handleOverview)
			pr.Get("/analytics/sources", s.handleAnalyticsSources)
			pr.Get("/analytics/visits", s.handleAnalyticsVisits)

			pr.Get("/system/info", s.handleSystemInfo)
			pr.Get("/system/updates/check", s.handleUpdatesCheck)
			pr.Post("/system/updates/apply", s.handleUpdatesApply)
			pr.Get("/system/updates/jobs/{id}", s.handleUpdateJob)
			pr.Get("/system/updates/history", s.handleUpdateHistory)
		})
	})

	webHandler := webui.Handler()
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		p := req.URL.Path
		switch {
		case p == "/api" || strings.HasPrefix(p, "/api/"):
			writeError(w, http.StatusNotFound, "接口不存在", "not_found")
		case p == "/go" || strings.HasPrefix(p, "/go/"),
			p == "/r" || strings.HasPrefix(p, "/r/"),
			p == "/blog" || strings.HasPrefix(p, "/blog/"):
			s.writeNotFoundHTML(w, req)
		case webui.IsAsset(p):
			webHandler.ServeHTTP(w, req)
		default:
			s.writeNotFoundHTML(w, req)
		}
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api") {
			writeError(w, http.StatusMethodNotAllowed, "请求方法不允许", "method_not_allowed")
			return
		}
		http.Error(w, "405 method not allowed", http.StatusMethodNotAllowed)
	})
	return r
}
