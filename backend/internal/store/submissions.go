package store

import (
	"database/sql"
	"strings"
	"time"
)

// SubmissionLogQuery 是 submission_logs 的分页与筛选条件。
type SubmissionLogQuery struct {
	Start    int64
	End      int64
	Engine   string
	Status   string
	Page     int
	PageSize int
}

// SubmissionKPI 是区间内提交 KPI 汇总。
type SubmissionKPI struct {
	URLsSubmitted int64
	Success       int64
	Failed        int64
}

// SubmissionEngineStat 是单个引擎的区间统计。
type SubmissionEngineStat struct {
	Engine          string
	Success         int64
	Failed          int64
	LastSubmittedAt sql.NullInt64
}

// SubmissionDailyStat 是按站点时区切日后的单日提交统计。
type SubmissionDailyStat struct {
	Date    string
	Success int64
	Failed  int64
}

// InsertSubmissionLog 写入一条提交日志（created_at 为零时取当前 Unix 秒）。
func (s *Store) InsertSubmissionLog(l *SubmissionLog) error {
	if l.CreatedAt <= 0 {
		l.CreatedAt = nowUnix()
	}
	if l.Mode == "" {
		l.Mode = "auto"
	}
	res, err := s.db.Exec(
		`INSERT INTO submission_logs(engine, url, article_id, mode, status, http_status, submitted_count, message, response_json, created_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.Engine, l.URL, l.ArticleID, l.Mode, l.Status, l.HTTPStatus, l.SubmittedCount,
		l.Message, l.ResponseJSON, l.CreatedAt,
	)
	if err != nil {
		return err
	}
	l.ID, _ = res.LastInsertId()
	return nil
}

func submissionLogWhere(q SubmissionLogQuery) (string, []any) {
	where := []string{"1=1"}
	args := []any{}
	if q.Start > 0 {
		where = append(where, "created_at >= ?")
		args = append(args, q.Start)
	}
	if q.End > 0 {
		where = append(where, "created_at < ?")
		args = append(args, q.End)
	}
	if v := strings.TrimSpace(q.Engine); v != "" {
		where = append(where, "engine = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(q.Status); v != "" {
		where = append(where, "status = ?")
		args = append(args, v)
	}
	return strings.Join(where, " AND "), args
}

// ListSubmissionLogs 按 created_at/id 倒序分页查询提交日志。
func (s *Store) ListSubmissionLogs(q SubmissionLogQuery) ([]SubmissionLog, int64, error) {
	page, pageSize := q.Page, q.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	cond, args := submissionLogWhere(q)
	var total int64
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM submission_logs WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	query := `SELECT id, engine, url, article_id, mode, status, http_status, submitted_count,
		message, response_json, created_at FROM submission_logs WHERE ` + cond +
		` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`
	rows, err := s.db.Query(query, append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]SubmissionLog, 0)
	for rows.Next() {
		var l SubmissionLog
		if err := rows.Scan(&l.ID, &l.Engine, &l.URL, &l.ArticleID, &l.Mode, &l.Status,
			&l.HTTPStatus, &l.SubmittedCount, &l.Message, &l.ResponseJSON, &l.CreatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, l)
	}
	return items, total, rows.Err()
}

// SubmissionSummary 统计区间内的 KPI、按引擎聚合与最近一次成功提交时间。
func (s *Store) SubmissionSummary(start, end int64) (SubmissionKPI, []SubmissionEngineStat, error) {
	var kpi SubmissionKPI
	err := s.db.QueryRow(
		`SELECT COALESCE(SUM(CASE WHEN status = 'success' THEN submitted_count ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN status = 'success' THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0)
		 FROM submission_logs WHERE created_at >= ? AND created_at < ?`, start, end,
	).Scan(&kpi.URLsSubmitted, &kpi.Success, &kpi.Failed)
	if err != nil {
		return kpi, nil, err
	}
	rows, err := s.db.Query(
		`SELECT engine,
		        COALESCE(SUM(CASE WHEN status = 'success' THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0),
		        MAX(CASE WHEN status = 'success' THEN created_at END)
		 FROM submission_logs WHERE created_at >= ? AND created_at < ? GROUP BY engine`,
		start, end,
	)
	if err != nil {
		return kpi, nil, err
	}
	defer rows.Close()
	stats := make([]SubmissionEngineStat, 0)
	for rows.Next() {
		var st SubmissionEngineStat
		if err := rows.Scan(&st.Engine, &st.Success, &st.Failed, &st.LastSubmittedAt); err != nil {
			return kpi, nil, err
		}
		stats = append(stats, st)
	}
	return kpi, stats, rows.Err()
}

// SubmissionDailyStats 按指定时区将区间内日志切日汇总（调用方负责补齐无数据的日期）。
func (s *Store) SubmissionDailyStats(start, end int64, loc *time.Location) (map[string]SubmissionDailyStat, error) {
	if loc == nil {
		loc = time.UTC
	}
	rows, err := s.db.Query(
		`SELECT created_at, status FROM submission_logs WHERE created_at >= ? AND created_at < ?`, start, end,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]SubmissionDailyStat)
	for rows.Next() {
		var ts int64
		var status string
		if err := rows.Scan(&ts, &status); err != nil {
			return nil, err
		}
		day := time.Unix(ts, 0).In(loc).Format("2006-01-02")
		d := out[day]
		d.Date = day
		if status == "success" {
			d.Success++
		} else if status == "failed" {
			d.Failed++
		}
		out[day] = d
	}
	return out, rows.Err()
}

// HasRecentSuccessfulSubmission 检查同一 (url, engine) 是否存在 >= since 的成功记录，用于去重。
func (s *Store) HasRecentSuccessfulSubmission(url, engine string, since int64) (bool, error) {
	var n int
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM submission_logs
		 WHERE url = ? AND engine = ? AND status = 'success' AND created_at >= ?`,
		url, engine, since,
	).Scan(&n)
	return n > 0, err
}
