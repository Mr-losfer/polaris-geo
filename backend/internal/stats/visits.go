package stats

import (
	"context"
	"database/sql"
	"strings"
)

// VisitItem is a visit row in the analytics detail table.
type VisitItem struct {
	ID        int64  `json:"id"`
	Ts        string `json:"ts"`
	Event     string `json:"event"`
	Path      string `json:"path"`
	Title     string `json:"title"`
	Referer   string `json:"referer"`
	Source    string `json:"source"`
	Engine    string `json:"engine"`
	Device    string `json:"device"`
	VisitorID string `json:"visitor_id"`
	Country   string `json:"country"`
	ArticleID *int64 `json:"article_id"`
	LinkID    *int64 `json:"link_id"`
}

// VisitsQuery holds filters for analytics visits.
type VisitsQuery struct {
	Range    *RangeParams
	Source   string
	Engine   string
	Event    string
	Page     int
	PageSize int
}

// VisitsResponse is the paginated visits response.
type VisitsResponse struct {
	Items    []VisitItem `json:"items"`
	Total    int64       `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
}

func nullIntPtr(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

// Visits lists visits newest first with optional source/engine/event filters.
func (s *Service) Visits(ctx context.Context, q *VisitsQuery) (*VisitsResponse, error) {
	if q == nil || q.Range == nil {
		return nil, badRequest("缺少时间范围")
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	where := []string{"ts >= ?", "ts < ?"}
	args := []any{q.Range.Start, q.Range.End}
	if v := strings.TrimSpace(q.Source); v != "" {
		where = append(where, "source = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(q.Engine); v != "" {
		where = append(where, "engine = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(q.Event); v != "" {
		where = append(where, "event = ?")
		args = append(args, v)
	}
	cond := strings.Join(where, " AND ")

	resp := &VisitsResponse{Items: []VisitItem{}, Page: page, PageSize: pageSize}
	if err := s.Store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM visits WHERE `+cond, args...).Scan(&resp.Total); err != nil {
		return nil, err
	}

	query := `SELECT id, ts, event, path, title, referer, source, engine, device, visitor_id, country, article_id, link_id
		FROM visits WHERE ` + cond + ` ORDER BY ts DESC, id DESC LIMIT ? OFFSET ?`
	rows, err := s.Store.DB().QueryContext(ctx, query, append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it VisitItem
		var ts int64
		var articleID, linkID sql.NullInt64
		if err := rows.Scan(&it.ID, &ts, &it.Event, &it.Path, &it.Title, &it.Referer, &it.Source, &it.Engine,
			&it.Device, &it.VisitorID, &it.Country, &articleID, &linkID); err != nil {
			return nil, err
		}
		it.Ts = unixRFC3339(ts)
		it.ArticleID = nullIntPtr(articleID)
		it.LinkID = nullIntPtr(linkID)
		resp.Items = append(resp.Items, it)
	}
	return resp, rows.Err()
}
