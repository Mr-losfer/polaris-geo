package stats

import (
	"context"
	"sort"
)

type flowRow struct {
	ts        int64
	event     string
	source    string
	engine    string
	visitorID string
	ipHash    string
}

func (s *Service) loadFlow(ctx context.Context, start, end int64) ([]flowRow, error) {
	rows, err := s.Store.DB().QueryContext(ctx,
		`SELECT ts, event, source, engine, visitor_id, ip_hash FROM visits WHERE ts >= ? AND ts < ?`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]flowRow, 0)
	for rows.Next() {
		var r flowRow
		if err := rows.Scan(&r.ts, &r.event, &r.source, &r.engine, &r.visitorID, &r.ipHash); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type flowAgg struct {
	pv      int64
	clicks  int64
	aiPV    int64
	uv      map[string]struct{}
	sources map[string]int64
	engines map[string]int64
}

func newFlowAgg() *flowAgg {
	return &flowAgg{
		uv:      make(map[string]struct{}),
		sources: make(map[string]int64),
		engines: make(map[string]int64),
	}
}

func (a *flowAgg) add(r flowRow) {
	switch r.event {
	case "click":
		a.clicks++
	case "pageview", "":
		a.pv++
		a.sources[r.source]++
		if r.source == "ai" {
			a.aiPV++
		}
		if r.engine != "" {
			a.engines[r.engine]++
		}
		if key := visitorKey(r.visitorID, r.ipHash); key != "" {
			a.uv[key] = struct{}{}
		}
	}
}

func (a *flowAgg) uvCount() int64 { return int64(len(a.uv)) }

var sourceLabels = []struct {
	key   string
	label string
}{
	{"ai", "AI 搜索"},
	{"search", "自然搜索"},
	{"direct", "直接访问"},
	{"social", "社交媒体"},
	{"external", "外部引荐"},
}

func buildSources(agg *flowAgg) []NameValue {
	out := make([]NameValue, 0, len(sourceLabels))
	for _, sl := range sourceLabels {
		v := agg.sources[sl.key]
		if v <= 0 {
			continue
		}
		out = append(out, NameValue{Name: sl.label, Value: v, Pct: ratioPct(v, agg.pv)})
	}
	return out
}

func buildEngines(engines map[string]int64, limit int) []NameValue {
	out := make([]NameValue, 0, len(engines))
	var total int64
	for name, v := range engines {
		if v <= 0 {
			continue
		}
		total += v
		out = append(out, NameValue{Name: name, Value: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Value != out[j].Value {
			return out[i].Value > out[j].Value
		}
		return out[i].Name < out[j].Name
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	for i := range out {
		out[i].Pct = ratioPct(out[i].Value, total)
	}
	return out
}

// TopArticlesInRange returns top articles by views/clicks within the range.
func (s *Service) topArticles(ctx context.Context, start, end int64) ([]TopArticle, error) {
	rows, err := s.Store.DB().QueryContext(ctx, `
		SELECT t.id, t.title, t.views, t.clicks FROM (
			SELECT a.id AS id, a.title AS title,
				(SELECT COUNT(*) FROM visits v WHERE v.article_id = a.id AND v.event = 'pageview' AND v.ts >= ? AND v.ts < ?) AS views,
				(SELECT COUNT(*) FROM visits v WHERE v.article_id = a.id AND v.event = 'click' AND v.ts >= ? AND v.ts < ?) AS clicks
			FROM articles a
		) t WHERE t.views > 0 OR t.clicks > 0 ORDER BY t.views DESC, t.clicks DESC, t.id DESC LIMIT 5`,
		start, end, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TopArticle, 0)
	for rows.Next() {
		var t TopArticle
		if err := rows.Scan(&t.ID, &t.Title, &t.Views, &t.Clicks); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) topLinks(ctx context.Context, start, end int64) ([]TopLink, error) {
	rows, err := s.Store.DB().QueryContext(ctx, `
		SELECT l.id, l.slug, l.title, l.target_url, COUNT(v.id) AS clicks
		FROM links l JOIN visits v ON v.link_id = l.id AND v.event = 'click' AND v.ts >= ? AND v.ts < ?
		GROUP BY l.id ORDER BY clicks DESC, l.id DESC LIMIT 5`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TopLink, 0)
	for rows.Next() {
		var t TopLink
		if err := rows.Scan(&t.ID, &t.Slug, &t.Title, &t.TargetURL, &t.Clicks); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) topKeywords(ctx context.Context, start, end int64) ([]TopKeyword, error) {
	rows, err := s.Store.DB().QueryContext(ctx, `
		SELECT k.keyword, COUNT(DISTINCT a.id) AS articles,
			COALESCE(SUM((SELECT COUNT(*) FROM visits v WHERE v.article_id = a.id AND v.event = 'pageview' AND v.ts >= ? AND v.ts < ?)), 0) AS views,
			COALESCE(SUM((SELECT COUNT(*) FROM visits v WHERE v.article_id = a.id AND v.event = 'click' AND v.ts >= ? AND v.ts < ?)), 0) AS clicks
		FROM keywords k JOIN articles a ON a.keyword_id = k.id
		GROUP BY k.id ORDER BY views DESC, clicks DESC, articles DESC, k.id ASC LIMIT 5`,
		start, end, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TopKeyword, 0)
	for rows.Next() {
		var t TopKeyword
		if err := rows.Scan(&t.Keyword, &t.Articles, &t.Views, &t.Clicks); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
