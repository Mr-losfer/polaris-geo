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

// SubmissionKPIs 是收录提交概览的 KPI 区块。
type SubmissionKPIs struct {
	URLsSubmitted     int64   `json:"urls_submitted"`
	Success           int64   `json:"success"`
	Failed            int64   `json:"failed"`
	SuccessRate       float64 `json:"success_rate"`
	EnabledEngines    int64   `json:"enabled_engines"`
	ZeroConfigEngines int64   `json:"zero_config_engines"`
}

// SubmissionEngine 是单个引擎的提交统计。
type SubmissionEngine struct {
	Engine          string  `json:"engine"`
	Name            string  `json:"name"`
	Mode            string  `json:"mode"`
	Enabled         bool    `json:"enabled"`
	Success         int64   `json:"success"`
	Failed          int64   `json:"failed"`
	SuccessRate     float64 `json:"success_rate"`
	LastSubmittedAt *string `json:"last_submitted_at"`
}

// SubmissionTimePoint 是按天补齐后的提交趋势点。
type SubmissionTimePoint struct {
	Date    string `json:"date"`
	Success int64  `json:"success"`
	Failed  int64  `json:"failed"`
}

// SubmissionRecent 是最近一条提交日志。
type SubmissionRecent struct {
	ID         int64  `json:"id"`
	Ts         string `json:"ts"`
	Engine     string `json:"engine"`
	URL        string `json:"url"`
	ArticleID  *int64 `json:"article_id"`
	Mode       string `json:"mode"`
	Status     string `json:"status"`
	HTTPStatus int    `json:"http_status"`
	Message    string `json:"message"`
}

// SubmissionsResponse 是 GET /submissions/overview 的响应。
type SubmissionsResponse struct {
	Range      string                `json:"range"`
	KPIs       SubmissionKPIs        `json:"kpis"`
	Engines    []SubmissionEngine    `json:"engines"`
	Timeseries []SubmissionTimePoint `json:"timeseries"`
	Recent     []SubmissionRecent    `json:"recent"`
}

// DashboardSubmissionEngine 是 Dashboard 提交收录区块的按引擎分布。
type DashboardSubmissionEngine struct {
	Name    string `json:"name"`
	Success int64  `json:"success"`
	Failed  int64  `json:"failed"`
}

// DashboardSubmissions 是 GET /dashboard/overview 新增的 submissions 区块。
type DashboardSubmissions struct {
	URLs        int64                       `json:"urls"`
	Success     int64                       `json:"success"`
	Failed      int64                       `json:"failed"`
	SuccessRate float64                     `json:"success_rate"`
	Engines     []DashboardSubmissionEngine `json:"engines"`
	Recent      []SubmissionRecent          `json:"recent"`
}

// OverviewResponse is the response of GET /dashboard/overview.
type OverviewResponse struct {
	Range          string                `json:"range"`
	KPIs           KPIs                  `json:"kpis"`
	Deltas         Deltas                `json:"deltas"`
	Timeseries     []TimePoint           `json:"timeseries"`
	Sources        []NameValue           `json:"sources"`
	Engines        []NameValue           `json:"engines"`
	TopArticles    []TopArticle          `json:"top_articles"`
	TopLinks       []TopLink             `json:"top_links"`
	TopKeywords    []TopKeyword          `json:"top_keywords"`
	RecentArticles []RecentArticle       `json:"recent_articles"`
	RecentVisits   []RecentVisit         `json:"recent_visits"`
	Submissions    *DashboardSubmissions `json:"submissions"`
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
