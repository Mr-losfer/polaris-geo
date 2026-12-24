package stats

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

func newTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := st.EnsureSecret("test-secret"); err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting("site.timezone", "Asia/Shanghai")
	_ = st.SetSetting("site.url", "https://polaris.example.com")
	loc, _ := time.LoadLocation("Asia/Shanghai")
	fixed := time.Date(2026, 12, 10, 10, 0, 0, 0, loc)
	return &Service{Store: st, Now: func() time.Time { return fixed }}, st
}

func insertVisit(t *testing.T, st *store.Store, v store.Visit) {
	t.Helper()
	if v.Event == "" {
		v.Event = "pageview"
	}
	if err := st.InsertVisit(&v); err != nil {
		t.Fatal(err)
	}
}

func nullID(id int64) sql.NullInt64 {
	if id == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: id, Valid: true}
}

func TestOverview(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()
	loc, _ := time.LoadLocation("Asia/Shanghai")

	// keyword + article
	kw := &store.Keyword{Keyword: "GEO 优化", Intent: "informational", Priority: 80, Status: "active", Locale: "zh-CN"}
	if err := st.CreateKeyword(kw); err != nil {
		t.Fatal(err)
	}
	art := &store.Article{
		KeywordID: sql.NullInt64{Int64: kw.ID, Valid: true},
		Keyword:   kw.Keyword, Title: "GEO 优化指南", Slug: "geo-guide", Status: "published",
		PublishedAt: sql.NullInt64{Int64: time.Now().Unix(), Valid: true},
	}
	if err := st.CreateArticle(art); err != nil {
		t.Fatal(err)
	}
	link := &store.Link{Slug: "go1", TargetURL: "https://example.com", RedirectType: 302, Status: "active"}
	if err := st.CreateLink(link); err != nil {
		t.Fatal(err)
	}

	at := func(day, hour, min int) int64 {
		return time.Date(2026, 12, day, hour, min, 0, 0, loc).Unix()
	}
	// Current range: 2026-12-04 .. 2026-12-11 (7d)
	insertVisit(t, st, store.Visit{Ts: at(10, 9, 0), Event: "pageview", Path: "/blog/geo-guide", Source: "ai", Engine: "ChatGPT", VisitorID: "v1", IPHash: "h1", ArticleID: nullID(art.ID)})
	insertVisit(t, st, store.Visit{Ts: at(10, 8, 0), Event: "pageview", Path: "/blog/geo-guide", Source: "search", Engine: "百度", VisitorID: "v2", IPHash: "h2", ArticleID: nullID(art.ID), Referer: "https://www.baidu.com/s?wd=geo"})
	insertVisit(t, st, store.Visit{Ts: at(9, 10, 0), Event: "pageview", Path: "/", Source: "direct", VisitorID: "v3", IPHash: "h3", ArticleID: nullID(art.ID)})
	// 2026-12-09 23:30 UTC == 2026-12-10 07:30 Asia/Shanghai
	boundary := time.Date(2026, 12, 9, 23, 30, 0, 0, time.UTC).Unix()
	insertVisit(t, st, store.Visit{Ts: boundary, Event: "pageview", Path: "/blog/geo-guide", Source: "direct", VisitorID: "v4", IPHash: "h4", ArticleID: nullID(art.ID)})
	insertVisit(t, st, store.Visit{Ts: at(10, 9, 5), Event: "click", Path: "/blog/geo-guide", Source: "ai", Engine: "ChatGPT", VisitorID: "v1", IPHash: "h1", ArticleID: nullID(art.ID), LinkID: nullID(link.ID)})

	// Previous range: 2026-11-27 .. 2026-12-04
	insertVisit(t, st, store.Visit{Ts: at(2, 10, 0), Event: "pageview", Path: "/", Source: "ai", Engine: "Perplexity", VisitorID: "p1", IPHash: "ph1"})
	insertVisit(t, st, store.Visit{Ts: at(2, 11, 0), Event: "pageview", Path: "/", Source: "direct", VisitorID: "p2", IPHash: "ph2"})
	// Out of both ranges
	insertVisit(t, st, store.Visit{Ts: at(20, 10, 0), Event: "pageview", Path: "/old", Source: "direct", VisitorID: "old", IPHash: "oh"})

	rp, err := svc.ParseRange("7d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	ov, err := svc.Overview(ctx, rp)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Range != "7d" {
		t.Errorf("range = %q", ov.Range)
	}
	k := ov.KPIs
	if k.PV != 4 || k.UV != 4 || k.Clicks != 1 {
		t.Errorf("pv/uv/clicks = %d/%d/%d, want 4/4/1", k.PV, k.UV, k.Clicks)
	}
	if k.Articles != 1 || k.Published != 1 || k.Keywords != 1 {
		t.Errorf("totals = %+v", k)
	}
	if k.AIPV != 1 || k.AIShare != 0.25 || k.CTR != 0.25 {
		t.Errorf("ai_pv/ai_share/ctr = %d/%v/%v", k.AIPV, k.AIShare, k.CTR)
	}
	if ov.Deltas.PV == nil || *ov.Deltas.PV != 100.0 {
		t.Errorf("pv delta = %v, want 100.0", ov.Deltas.PV)
	}
	if ov.Deltas.UV == nil || *ov.Deltas.UV != 100.0 {
		t.Errorf("uv delta = %v, want 100.0", ov.Deltas.UV)
	}
	if ov.Deltas.Clicks != nil {
		t.Errorf("clicks delta = %v, want nil", *ov.Deltas.Clicks)
	}

	if len(ov.Timeseries) != 7 {
		t.Fatalf("timeseries len = %d", len(ov.Timeseries))
	}
	if ov.Timeseries[5].Date != "2026-12-09" || ov.Timeseries[5].PV != 1 || ov.Timeseries[5].UV != 1 {
		t.Errorf("12-09 point = %+v", ov.Timeseries[5])
	}
	if ov.Timeseries[6].Date != "2026-12-10" || ov.Timeseries[6].PV != 3 || ov.Timeseries[6].UV != 3 || ov.Timeseries[6].Clicks != 1 {
		t.Errorf("12-10 point = %+v", ov.Timeseries[6])
	}
	if ov.Timeseries[0].Date != "2026-12-04" || ov.Timeseries[0].PV != 0 {
		t.Errorf("first point = %+v", ov.Timeseries[0])
	}

	if len(ov.Sources) != 3 {
		t.Fatalf("sources = %+v", ov.Sources)
	}
	wantSources := []struct {
		name  string
		value int64
		pct   float64
	}{
		{"AI 搜索", 1, 25},
		{"自然搜索", 1, 25},
		{"直接访问", 2, 50},
	}
	for i, w := range wantSources {
		if ov.Sources[i].Name != w.name || ov.Sources[i].Value != w.value || ov.Sources[i].Pct != w.pct {
			t.Errorf("source[%d] = %+v, want %+v", i, ov.Sources[i], w)
		}
	}
	if len(ov.Engines) != 2 || ov.Engines[0].Name != "ChatGPT" || ov.Engines[0].Value != 1 || ov.Engines[1].Name != "百度" {
		t.Errorf("engines = %+v", ov.Engines)
	}
	if len(ov.TopArticles) != 1 || ov.TopArticles[0].Views != 4 || ov.TopArticles[0].Clicks != 1 {
		t.Errorf("top_articles = %+v", ov.TopArticles)
	}
	if len(ov.TopLinks) != 1 || ov.TopLinks[0].Slug != "go1" || ov.TopLinks[0].Clicks != 1 {
		t.Errorf("top_links = %+v", ov.TopLinks)
	}
	if len(ov.TopKeywords) != 1 || ov.TopKeywords[0].Keyword != "GEO 优化" || ov.TopKeywords[0].Articles != 1 || ov.TopKeywords[0].Views != 4 || ov.TopKeywords[0].Clicks != 1 {
		t.Errorf("top_keywords = %+v", ov.TopKeywords)
	}
	if len(ov.RecentArticles) != 1 || ov.RecentArticles[0].Title != "GEO 优化指南" {
		t.Errorf("recent_articles = %+v", ov.RecentArticles)
	}
	if len(ov.RecentVisits) != 8 {
		t.Errorf("recent_visits len = %d, want 8", len(ov.RecentVisits))
	}
}
