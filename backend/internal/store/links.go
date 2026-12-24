package store

import (
	"database/sql"
	"errors"
	"strings"
)

const linkColumns = `id, slug, target_url, title, redirect_type, utm_source, utm_medium, utm_campaign,
	status, expires_at, clicks, last_click_at, created_at, updated_at`

func scanLink(sc rowScanner) (*Link, error) {
	l := &Link{}
	err := sc.Scan(&l.ID, &l.Slug, &l.TargetURL, &l.Title, &l.RedirectType, &l.UTMSource, &l.UTMMedium,
		&l.UTMCampaign, &l.Status, &l.ExpiresAt, &l.Clicks, &l.LastClickAt, &l.CreatedAt, &l.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return l, nil
}

// ListLinks 分页查询链接。
func (s *Store) ListLinks(q string, page, pageSize int) ([]Link, int64, error) {
	where := "1=1"
	args := []any{}
	if q = strings.TrimSpace(q); q != "" {
		where = "(slug LIKE ? OR title LIKE ? OR target_url LIKE ?)"
		args = append(args, "%"+q+"%", "%"+q+"%", "%"+q+"%")
	}
	var total int64
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM links WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Query(`SELECT `+linkColumns+` FROM links WHERE `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]Link, 0)
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *l)
	}
	return items, total, rows.Err()
}

// GetLink 按 ID 查询链接。
func (s *Store) GetLink(id int64) (*Link, error) {
	l, err := scanLink(s.db.QueryRow(`SELECT `+linkColumns+` FROM links WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return l, err
}

// GetLinkBySlug 按 slug 查询链接。
func (s *Store) GetLinkBySlug(slug string) (*Link, error) {
	l, err := scanLink(s.db.QueryRow(`SELECT `+linkColumns+` FROM links WHERE slug = ?`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return l, err
}

// LinkSlugExists 判断 slug 是否被占用。
func (s *Store) LinkSlugExists(slug string, excludeID int64) (bool, error) {
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM links WHERE slug = ? AND id <> ?`, slug, excludeID).Scan(&n)
	return n > 0, err
}

// CreateLink 创建链接。
func (s *Store) CreateLink(l *Link) error {
	now := nowUnix()
	l.CreatedAt = now
	l.UpdatedAt = now
	res, err := s.db.Exec(
		`INSERT INTO links(slug, target_url, title, redirect_type, utm_source, utm_medium, utm_campaign,
		 status, expires_at, clicks, last_click_at, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.Slug, l.TargetURL, l.Title, l.RedirectType, l.UTMSource, l.UTMMedium, l.UTMCampaign,
		l.Status, l.ExpiresAt, l.Clicks, l.LastClickAt, l.CreatedAt, l.UpdatedAt,
	)
	if err != nil {
		if isUniqueErr(err) {
			return ErrConflict
		}
		return err
	}
	id, _ := res.LastInsertId()
	l.ID = id
	return nil
}

// UpdateLink 全量更新链接配置。
func (s *Store) UpdateLink(l *Link) error {
	l.UpdatedAt = nowUnix()
	_, err := s.db.Exec(
		`UPDATE links SET slug = ?, target_url = ?, title = ?, redirect_type = ?, utm_source = ?,
		 utm_medium = ?, utm_campaign = ?, status = ?, expires_at = ?, updated_at = ? WHERE id = ?`,
		l.Slug, l.TargetURL, l.Title, l.RedirectType, l.UTMSource, l.UTMMedium, l.UTMCampaign,
		l.Status, l.ExpiresAt, l.UpdatedAt, l.ID,
	)
	if err != nil && isUniqueErr(err) {
		return ErrConflict
	}
	return err
}

// DeleteLink 删除链接。
func (s *Store) DeleteLink(id int64) error {
	_, err := s.db.Exec(`DELETE FROM links WHERE id = ?`, id)
	return err
}

// IncrementLinkClick 原子累加点击并记录最近点击时间。
func (s *Store) IncrementLinkClick(id, ts int64) error {
	_, err := s.db.Exec(`UPDATE links SET clicks = clicks + 1, last_click_at = ? WHERE id = ?`, ts, id)
	return err
}

// CountLinks 返回链接总数。
func (s *Store) CountLinks() (int64, error) {
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM links`).Scan(&n)
	return n, err
}
