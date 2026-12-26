package stats

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
	"github.com/Mr-losfer/polaris-geo/backend/internal/submitter"
)

func TestSubmissionsAggregation(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()
	loc, _ := time.LoadLocation("Asia/Shanghai")

	if err := st.SetSettings(map[string]string{
		submitter.KeyIndexNowKey:                       "0123456789abcdef0123456789abcdef",
		submitter.EnabledKey(submitter.EngineIndexNow): "true",
		submitter.EnabledKey(submitter.EngineBaiduAPI): "true",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetEncryptedSetting(submitter.KeyBaiduToken, "test-baidu-token"); err != nil {
		t.Fatal(err)
	}

	at := func(day, hour int) int64 {
		return time.Date(2026, 12, day, hour, 0, 0, 0, loc).Unix()
	}
	logs := []store.SubmissionLog{
		{Engine: "indexnow", URL: "https://polaris.example.com/blog/a", Mode: "auto", Status: "success",
			HTTPStatus: 200, SubmittedCount: 1, Message: "ok", CreatedAt: at(9, 10)},
		{Engine: "indexnow", URL: "https://polaris.example.com/blog/b", Mode: "manual", Status: "failed",
			HTTPStatus: 400, SubmittedCount: 0, Message: "bad", CreatedAt: at(10, 9)},
		{Engine: "baidu_api", URL: "https://polaris.example.com/blog/a", ArticleID: sql.NullInt64{Int64: 1, Valid: true},
			Mode: "scheduled", Status: "success", HTTPStatus: 200, SubmittedCount: 1, Message: "ok", CreatedAt: at(10, 11)},
	}
	for i := range logs {
		if err := st.InsertSubmissionLog(&logs[i]); err != nil {
			t.Fatal(err)
		}
	}

	rp, err := svc.ParseRange("7d", "", "")
	if err != nil {
		t.Fatal(err)
	}
	ov, err := svc.Submissions(ctx, rp)
	if err != nil {
		t.Fatal(err)
	}
	if ov.KPIs.URLsSubmitted != 2 || ov.KPIs.Success != 2 || ov.KPIs.Failed != 1 || ov.KPIs.SuccessRate != 0.6667 {
		t.Errorf("kpis = %+v", ov.KPIs)
	}
	if ov.KPIs.EnabledEngines != 3 || ov.KPIs.ZeroConfigEngines != 2 {
		t.Errorf("enabled engines = %+v", ov.KPIs)
	}
	if len(ov.Timeseries) != 7 || ov.Timeseries[5].Date != "2026-12-09" || ov.Timeseries[5].Success != 1 ||
		ov.Timeseries[6].Date != "2026-12-10" || ov.Timeseries[6].Success != 1 || ov.Timeseries[6].Failed != 1 {
		t.Errorf("timeseries = %+v", ov.Timeseries)
	}
	if len(ov.Recent) != 3 || ov.Recent[0].Engine != "baidu_api" || ov.Recent[0].ArticleID == nil || *ov.Recent[0].ArticleID != 1 {
		t.Errorf("recent = %+v", ov.Recent)
	}
	foundIndexNow := false
	for _, e := range ov.Engines {
		if e.Engine == "indexnow" {
			foundIndexNow = true
			if e.Success != 1 || e.Failed != 1 || e.SuccessRate != 0.5 || e.LastSubmittedAt == nil {
				t.Errorf("indexnow engine stat = %+v", e)
			}
		}
	}
	if !foundIndexNow {
		t.Errorf("engines = %+v", ov.Engines)
	}

	dash, err := svc.DashboardSubmissions(ctx, rp)
	if err != nil {
		t.Fatal(err)
	}
	if dash.URLs != 2 || dash.Success != 2 || dash.Failed != 1 || dash.SuccessRate != 0.6667 || len(dash.Recent) != 3 {
		t.Errorf("dashboard submissions = %+v", dash)
	}
}
