package stats

import (
	"context"
	"time"
)

// Overview aggregates the dashboard overview for a range.
func (s *Service) Overview(ctx context.Context, rp *RangeParams) (*OverviewResponse, error) {
	curRows, err := s.loadFlow(ctx, rp.Start, rp.End)
	if err != nil {
		return nil, err
	}
	prevRows, err := s.loadFlow(ctx, rp.PrevStart, rp.PrevEnd)
	if err != nil {
		return nil, err
	}
	cur := newFlowAgg()
	for _, r := range curRows {
		cur.add(r)
	}
	prev := newFlowAgg()
	for _, r := range prevRows {
		prev.add(r)
	}

	articles, err := s.Store.CountArticles()
	if err != nil {
		return nil, err
	}
	published, err := s.Store.CountPublishedArticles()
	if err != nil {
		return nil, err
	}
	keywords, err := s.Store.CountKeywords()
	if err != nil {
		return nil, err
	}

	resp := &OverviewResponse{
		Range: rp.Label,
		KPIs: KPIs{
			PV:        cur.pv,
			UV:        cur.uvCount(),
			Clicks:    cur.clicks,
			Articles:  articles,
			Published: published,
			Keywords:  keywords,
			AIPV:      cur.aiPV,
			AIShare:   ratio4(cur.aiPV, cur.pv),
			CTR:       ratio4(cur.clicks, cur.pv),
		},
		Deltas: Deltas{
			PV:     pctDelta(cur.pv, prev.pv),
			UV:     pctDelta(cur.uvCount(), prev.uvCount()),
			Clicks: pctDelta(cur.clicks, prev.clicks),
		},
		Timeseries:     buildTimeseries(rp, curRows),
		Sources:        buildSources(cur),
		Engines:        buildEngines(cur.engines, 10),
		TopArticles:    []TopArticle{},
		TopLinks:       []TopLink{},
		TopKeywords:    []TopKeyword{},
		RecentArticles: []RecentArticle{},
		RecentVisits:   []RecentVisit{},
	}

	if resp.TopArticles, err = s.topArticles(ctx, rp.Start, rp.End); err != nil {
		return nil, err
	}
	if resp.TopLinks, err = s.topLinks(ctx, rp.Start, rp.End); err != nil {
		return nil, err
	}
	if resp.TopKeywords, err = s.topKeywords(ctx, rp.Start, rp.End); err != nil {
		return nil, err
	}
	if resp.RecentArticles, err = s.recentArticles(ctx); err != nil {
		return nil, err
	}
	if resp.RecentVisits, err = s.recentVisits(ctx); err != nil {
		return nil, err
	}
	if resp.Submissions, err = s.DashboardSubmissions(ctx, rp); err != nil {
		return nil, err
	}
	return resp, nil
}

func buildTimeseries(rp *RangeParams, rows []flowRow) []TimePoint {
	points := make([]TimePoint, rp.Days)
	idx := make(map[string]int, rp.Days)
	for i := 0; i < rp.Days; i++ {
		d := rp.From.AddDate(0, 0, i).Format("2006-01-02")
		points[i] = TimePoint{Date: d}
		idx[d] = i
	}
	uvSets := make([]map[string]struct{}, rp.Days)
	for _, r := range rows {
		d := time.Unix(r.ts, 0).In(rp.Loc).Format("2006-01-02")
		i, ok := idx[d]
		if !ok {
			continue
		}
		if r.event == "click" {
			points[i].Clicks++
			continue
		}
		if r.event != "" && r.event != "pageview" {
			continue
		}
		points[i].PV++
		key := visitorKey(r.visitorID, r.ipHash)
		if key != "" {
			if uvSets[i] == nil {
				uvSets[i] = make(map[string]struct{})
			}
			uvSets[i][key] = struct{}{}
		}
	}
	for i := range points {
		points[i].UV = int64(len(uvSets[i]))
	}
	return points
}

func (s *Service) recentArticles(ctx context.Context) ([]RecentArticle, error) {
	rows, err := s.Store.DB().QueryContext(ctx,
		`SELECT id, title, keyword, status, created_at FROM articles ORDER BY created_at DESC, id DESC LIMIT 5`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RecentArticle, 0)
	for rows.Next() {
		var a RecentArticle
		var created int64
		if err := rows.Scan(&a.ID, &a.Title, &a.Keyword, &a.Status, &created); err != nil {
			return nil, err
		}
		a.CreatedAt = unixRFC3339(created)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) recentVisits(ctx context.Context) ([]RecentVisit, error) {
	rows, err := s.Store.DB().QueryContext(ctx,
		`SELECT ts, path, source, engine, referer FROM visits ORDER BY ts DESC, id DESC LIMIT 8`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RecentVisit, 0)
	for rows.Next() {
		var v RecentVisit
		var ts int64
		if err := rows.Scan(&ts, &v.Path, &v.Source, &v.Engine, &v.Referer); err != nil {
			return nil, err
		}
		v.Ts = unixRFC3339(ts)
		out = append(out, v)
	}
	return out, rows.Err()
}
