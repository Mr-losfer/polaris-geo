package stats

import (
	"context"
	"net/url"
	"sort"
	"strings"
)

// RefererItem is a referer domain count.
type RefererItem struct {
	Domain string `json:"domain"`
	Value  int64  `json:"value"`
}

// DeviceItem is a device distribution entry.
type DeviceItem struct {
	Name  string `json:"name"`
	Value int64  `json:"value"`
}

// TopPage is a top page entry.
type TopPage struct {
	Path   string `json:"path"`
	Views  int64  `json:"views"`
	Clicks int64  `json:"clicks"`
	Unique int64  `json:"unique"`
}

// SourcesResponse is the response of GET /analytics/sources.
type SourcesResponse struct {
	Sources  []NameValue   `json:"sources"`
	Engines  []NameValue   `json:"engines"`
	Referers []RefererItem `json:"referers"`
	Devices  []DeviceItem  `json:"devices"`
	TopPages []TopPage     `json:"top_pages"`
}

var deviceLabels = map[string]string{
	"desktop": "桌面端",
	"mobile":  "移动端",
	"tablet":  "平板",
	"bot":     "机器人",
	"other":   "其他",
}

func refererDomain(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	return strings.TrimPrefix(h, "www.")
}

func siteHostFromSetting(siteURL string) string {
	raw := strings.TrimSpace(siteURL)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

type sourceScan struct {
	agg      *flowAgg
	referers map[string]int64
	devices  map[string]int64
}

func (s *Service) scanPageviews(ctx context.Context, rp *RangeParams, siteHost string) (*sourceScan, error) {
	out := &sourceScan{
		agg:      newFlowAgg(),
		referers: map[string]int64{},
		devices:  map[string]int64{},
	}
	rows, err := s.Store.DB().QueryContext(ctx,
		`SELECT source, engine, device, referer, visitor_id, ip_hash FROM visits
		 WHERE ts >= ? AND ts < ? AND (event = 'pageview' OR event = '')`, rp.Start, rp.End)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var source, engine, device, referer, visitorID, ipHash string
		if err := rows.Scan(&source, &engine, &device, &referer, &visitorID, &ipHash); err != nil {
			return nil, err
		}
		out.agg.add(flowRow{event: "pageview", source: source, engine: engine, visitorID: visitorID, ipHash: ipHash})
		devName := device
		if _, ok := deviceLabels[devName]; !ok || devName == "" {
			devName = "other"
		}
		out.devices[devName]++
		if dom := refererDomain(referer); dom != "" && (siteHost == "" || dom != siteHost) {
			out.referers[dom]++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Sources aggregates source/engine/referer/device distributions and top pages.
func (s *Service) Sources(ctx context.Context, rp *RangeParams) (*SourcesResponse, error) {
	siteHost := siteHostFromSetting(s.Store.StringSetting("site.url", ""))
	scan, err := s.scanPageviews(ctx, rp, siteHost)
	if err != nil {
		return nil, err
	}
	resp := &SourcesResponse{
		Sources:  buildSources(scan.agg),
		Engines:  buildEngines(scan.agg.engines, 10),
		Referers: make([]RefererItem, 0, len(scan.referers)),
		Devices:  make([]DeviceItem, 0, len(scan.devices)),
		TopPages: []TopPage{},
	}
	for domain, v := range scan.referers {
		resp.Referers = append(resp.Referers, RefererItem{Domain: domain, Value: v})
	}
	sort.Slice(resp.Referers, func(i, j int) bool {
		if resp.Referers[i].Value != resp.Referers[j].Value {
			return resp.Referers[i].Value > resp.Referers[j].Value
		}
		return resp.Referers[i].Domain < resp.Referers[j].Domain
	})
	if len(resp.Referers) > 10 {
		resp.Referers = resp.Referers[:10]
	}
	for key, v := range scan.devices {
		resp.Devices = append(resp.Devices, DeviceItem{Name: deviceLabels[key], Value: v})
	}
	sort.Slice(resp.Devices, func(i, j int) bool {
		if resp.Devices[i].Value != resp.Devices[j].Value {
			return resp.Devices[i].Value > resp.Devices[j].Value
		}
		return resp.Devices[i].Name < resp.Devices[j].Name
	})
	pages, err := s.topPages(ctx, rp)
	if err != nil {
		return nil, err
	}
	resp.TopPages = pages
	return resp, nil
}

func (s *Service) topPages(ctx context.Context, rp *RangeParams) ([]TopPage, error) {
	rows, err := s.Store.DB().QueryContext(ctx, `
		SELECT path,
			SUM(CASE WHEN event = 'pageview' OR event = '' THEN 1 ELSE 0 END) AS views,
			SUM(CASE WHEN event = 'click' THEN 1 ELSE 0 END) AS clicks,
			COUNT(DISTINCT CASE WHEN event = 'pageview' OR event = '' THEN COALESCE(NULLIF(visitor_id, ''), ip_hash) END) AS uniq
		FROM visits WHERE ts >= ? AND ts < ? AND path <> ''
		GROUP BY path HAVING views > 0 OR clicks > 0
		ORDER BY views DESC, clicks DESC, path ASC LIMIT 10`, rp.Start, rp.End)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TopPage, 0)
	for rows.Next() {
		var p TopPage
		if err := rows.Scan(&p.Path, &p.Views, &p.Clicks, &p.Unique); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
