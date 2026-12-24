package stats

import (
	"math"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

// Service computes dashboard and analytics aggregations.
type Service struct {
	Store *store.Store
	Now   func() time.Time
}

// New creates a stats service.
func New(st *store.Store) *Service { return &Service{Store: st} }

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) timezone() string {
	return s.Store.StringSetting("site.timezone", "Asia/Shanghai")
}

// ParseRange resolves range query parameters using the configured timezone.
func (s *Service) ParseRange(rangeParam, fromParam, toParam string) (*RangeParams, error) {
	return ParseRange(rangeParam, fromParam, toParam, s.timezone(), s.now())
}

// KPIs is the overview KPI block.
type KPIs struct {
	PV        int64   `json:"pv"`
	UV        int64   `json:"uv"`
	Clicks    int64   `json:"clicks"`
	Articles  int64   `json:"articles"`
	Published int64   `json:"published"`
	Keywords  int64   `json:"keywords"`
	AIPV      int64   `json:"ai_pv"`
	AIShare   float64 `json:"ai_share"`
	CTR       float64 `json:"ctr"`
}

// Deltas holds period-over-period percentage changes (null when prev is 0).
type Deltas struct {
	PV     *float64 `json:"pv"`
	UV     *float64 `json:"uv"`
	Clicks *float64 `json:"clicks"`
}

// TimePoint is one day in the timeseries.
type TimePoint struct {
	Date   string `json:"date"`
	PV     int64  `json:"pv"`
	UV     int64  `json:"uv"`
	Clicks int64  `json:"clicks"`
}

// NameValue is a named distribution entry.
type NameValue struct {
	Name  string  `json:"name"`
	Value int64   `json:"value"`
	Pct   float64 `json:"pct"`
}

// TopArticle is a top article entry.
type TopArticle struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Views  int64  `json:"views"`
	Clicks int64  `json:"clicks"`
}

// TopLink is a top link entry.
type TopLink struct {
	ID        int64  `json:"id"`
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	TargetURL string `json:"target_url"`
	Clicks    int64  `json:"clicks"`
}

// TopKeyword is a top keyword entry.
type TopKeyword struct {
	Keyword  string `json:"keyword"`
	Articles int64  `json:"articles"`
	Views    int64  `json:"views"`
	Clicks   int64  `json:"clicks"`
}

// RecentArticle is a recent article entry.
type RecentArticle struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Keyword   string `json:"keyword"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

// RecentVisit is a recent visit entry.
type RecentVisit struct {
	Ts      string `json:"ts"`
	Path    string `json:"path"`
	Source  string `json:"source"`
	Engine  string `json:"engine"`
	Referer string `json:"referer"`
}

// OverviewResponse is the response of GET /dashboard/overview.
type OverviewResponse struct {
	Range          string          `json:"range"`
	KPIs           KPIs            `json:"kpis"`
	Deltas         Deltas          `json:"deltas"`
	Timeseries     []TimePoint     `json:"timeseries"`
	Sources        []NameValue     `json:"sources"`
	Engines        []NameValue     `json:"engines"`
	TopArticles    []TopArticle    `json:"top_articles"`
	TopLinks       []TopLink       `json:"top_links"`
	TopKeywords    []TopKeyword    `json:"top_keywords"`
	RecentArticles []RecentArticle `json:"recent_articles"`
	RecentVisits   []RecentVisit   `json:"recent_visits"`
}

func roundN(v float64, n int) float64 {
	p := math.Pow(10, float64(n))
	return math.Round(v*p) / p
}

func pctDelta(cur, prev int64) *float64 {
	if prev == 0 {
		return nil
	}
	v := roundN(float64(cur-prev)/float64(prev)*100, 1)
	return &v
}

func ratioPct(part, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return roundN(float64(part)/float64(total)*100, 1)
}

func ratio4(part, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return roundN(float64(part)/float64(total), 4)
}

func unixRFC3339(ts int64) string {
	if ts == 0 {
		return ""
	}
	return time.Unix(ts, 0).UTC().Format(time.RFC3339)
}

func visitorKey(visitorID, ipHash string) string {
	if visitorID != "" {
		return visitorID
	}
	if ipHash != "" {
		return ipHash
	}
	return ""
}
