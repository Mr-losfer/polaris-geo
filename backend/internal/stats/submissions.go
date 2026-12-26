package stats

import (
	"context"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
	"github.com/Mr-losfer/polaris-geo/backend/internal/submitter"
)

// Submissions 计算收录提交概览（与 Dashboard submissions 区块同源）。
func (s *Service) Submissions(ctx context.Context, rp *RangeParams) (*SubmissionsResponse, error) {
	kpi, engineStats, err := s.Store.SubmissionSummary(rp.Start, rp.End)
	if err != nil {
		return nil, err
	}
	daily, err := s.Store.SubmissionDailyStats(rp.Start, rp.End, rp.Loc)
	if err != nil {
		return nil, err
	}
	recentLogs, _, err := s.Store.ListSubmissionLogs(store.SubmissionLogQuery{
		Start: rp.Start, End: rp.End, Page: 1, PageSize: 8,
	})
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	metas := submitter.BuildEngineMetas(s.Store)
	metaByID := make(map[string]submitter.EngineMeta, len(metas))
	engines := make([]SubmissionEngine, 0, len(metas)+len(engineStats))
	seen := make(map[string]bool)
	for _, m := range metas {
		metaByID[m.ID] = m
		// 返回所有已配置/启用引擎（含 0 值）；baidu_js 为页面端行为，仅作为元数据展示。
		if m.Enabled && m.Configured {
			engines = append(engines, SubmissionEngine{
				Engine: m.ID, Name: m.Name, Mode: m.Mode, Enabled: m.Enabled,
			})
			seen[m.ID] = true
		}
	}
	for _, st := range engineStats {
		if seen[st.Engine] {
			continue
		}
		m := metaByID[st.Engine]
		name, mode := m.Name, m.Mode
		if name == "" {
			name = st.Engine
		}
		engines = append(engines, SubmissionEngine{
			Engine: st.Engine, Name: name, Mode: mode, Enabled: m.Enabled,
		})
		seen[st.Engine] = true
	}
	statsByEngine := make(map[string]store.SubmissionEngineStat, len(engineStats))
	for _, st := range engineStats {
		statsByEngine[st.Engine] = st
	}
	for i := range engines {
		st := statsByEngine[engines[i].Engine]
		engines[i].Success = st.Success
		engines[i].Failed = st.Failed
		engines[i].SuccessRate = ratio4(st.Success, st.Success+st.Failed)
		if st.LastSubmittedAt.Valid && st.LastSubmittedAt.Int64 > 0 {
			v := unixRFC3339(st.LastSubmittedAt.Int64)
			engines[i].LastSubmittedAt = &v
		}
	}

	var enabledEngines, zeroConfigEngines int64
	for _, id := range submitter.ActiveSubmitEngines(s.Store) {
		enabledEngines++
		if m, ok := metaByID[id]; ok && m.Mode == submitter.ModeZeroConfig {
			zeroConfigEngines++
		}
	}
	// baidu_js is page-side (no server-side submission log), but it is still an
	// enabled zero-config engine shown in the admin UI; include it in KPI counts.
	if submitter.EngineEnabled(s.Store, "baidu_js") {
		enabledEngines++
		zeroConfigEngines++
	}

	timeseries := make([]SubmissionTimePoint, rp.Days)
	for i := 0; i < rp.Days; i++ {
		day := rp.From.AddDate(0, 0, i).Format("2006-01-02")
		timeseries[i] = SubmissionTimePoint{Date: day}
		if d, ok := daily[day]; ok {
			timeseries[i].Success = d.Success
			timeseries[i].Failed = d.Failed
		}
	}

	recent := make([]SubmissionRecent, 0, len(recentLogs))
	for _, l := range recentLogs {
		recent = append(recent, toSubmissionRecent(l))
	}

	return &SubmissionsResponse{
		Range: rp.Label,
		KPIs: SubmissionKPIs{
			URLsSubmitted:     kpi.URLsSubmitted,
			Success:           kpi.Success,
			Failed:            kpi.Failed,
			SuccessRate:       ratio4(kpi.Success, kpi.Success+kpi.Failed),
			EnabledEngines:    enabledEngines,
			ZeroConfigEngines: zeroConfigEngines,
		},
		Engines:    engines,
		Timeseries: timeseries,
		Recent:     recent,
	}, nil
}

// DashboardSubmissions 由 Submissions 派生 Dashboard 所需字段，保证两处口径一致。
func (s *Service) DashboardSubmissions(ctx context.Context, rp *RangeParams) (*DashboardSubmissions, error) {
	ov, err := s.Submissions(ctx, rp)
	if err != nil {
		return nil, err
	}
	byEngine := make([]DashboardSubmissionEngine, 0, len(ov.Engines))
	for _, e := range ov.Engines {
		byEngine = append(byEngine, DashboardSubmissionEngine{
			Name: e.Name, Success: e.Success, Failed: e.Failed,
		})
	}
	recent := ov.Recent
	if recent == nil {
		recent = []SubmissionRecent{}
	}
	return &DashboardSubmissions{
		URLs:        ov.KPIs.URLsSubmitted,
		Success:     ov.KPIs.Success,
		Failed:      ov.KPIs.Failed,
		SuccessRate: ov.KPIs.SuccessRate,
		Engines:     byEngine,
		Recent:      recent,
	}, nil
}

func toSubmissionRecent(l store.SubmissionLog) SubmissionRecent {
	return SubmissionRecent{
		ID:         l.ID,
		Ts:         unixRFC3339(l.CreatedAt),
		Engine:     l.Engine,
		URL:        l.URL,
		ArticleID:  nullIntPtr(l.ArticleID),
		Mode:       l.Mode,
		Status:     l.Status,
		HTTPStatus: l.HTTPStatus,
		Message:    l.Message,
	}
}
