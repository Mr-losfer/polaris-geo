package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// ListKeywords 分页查询关键词，带文章数。
func (s *Store) ListKeywords(q, status string, page, pageSize int) ([]KeywordWithCount, int64, error) {
	where := []string{"1=1"}
	args := []any{}
	if q = strings.TrimSpace(q); q != "" {
		where = append(where, "k.keyword LIKE ?")
		args = append(args, "%"+q+"%")
	}
	if status = strings.TrimSpace(status); status != "" {
		where = append(where, "k.status = ?")
		args = append(args, status)
	}
	cond := strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM keywords k WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `SELECT k.id, k.keyword, k.intent, k.target_url, k.priority, k.status, k.locale,
		k.created_at, k.updated_at,
		(SELECT COUNT(*) FROM articles a WHERE a.keyword_id = k.id) AS article_count
		FROM keywords k WHERE ` + cond + ` ORDER BY k.priority DESC, k.id DESC LIMIT ? OFFSET ?`
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]KeywordWithCount, 0)
	for rows.Next() {
		var k KeywordWithCount
		if err := rows.Scan(&k.Keyword.ID, &k.Keyword.Keyword, &k.Keyword.Intent, &k.Keyword.TargetURL,
			&k.Keyword.Priority, &k.Keyword.Status, &k.Keyword.Locale,
			&k.Keyword.CreatedAt, &k.Keyword.UpdatedAt, &k.ArticleCount); err != nil {
			return nil, 0, err
		}
		items = append(items, k)
	}
	return items, total, rows.Err()
}

// GetKeyword 按 ID 查询关键词。
func (s *Store) GetKeyword(id int64) (*Keyword, error) {
	k := &Keyword{}
	err := s.db.QueryRow(
		`SELECT id, keyword, intent, target_url, priority, status, locale, created_at, updated_at
		 FROM keywords WHERE id = ?`, id,
	).Scan(&k.ID, &k.Keyword, &k.Intent, &k.TargetURL, &k.Priority, &k.Status, &k.Locale, &k.CreatedAt, &k.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return k, nil
}

// GetKeywordByText 按关键词文本查询。
func (s *Store) GetKeywordByText(text string) (*Keyword, error) {
	k := &Keyword{}
	err := s.db.QueryRow(
		`SELECT id, keyword, intent, target_url, priority, status, locale, created_at, updated_at
		 FROM keywords WHERE keyword = ?`, text,
	).Scan(&k.ID, &k.Keyword, &k.Intent, &k.TargetURL, &k.Priority, &k.Status, &k.Locale, &k.CreatedAt, &k.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return k, nil
}

// CreateKeyword 创建关键词。
func (s *Store) CreateKeyword(k *Keyword) error {
	now := nowUnix()
	res, err := s.db.Exec(
		`INSERT INTO keywords(keyword, intent, target_url, priority, status, locale, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		k.Keyword, k.Intent, k.TargetURL, k.Priority, k.Status, k.Locale, now, now,
	)
	if err != nil {
		if isUniqueErr(err) {
			return ErrConflict
		}
		return err
	}
	id, _ := res.LastInsertId()
	k.ID = id
	k.CreatedAt = now
	k.UpdatedAt = now
	return nil
}

// UpdateKeyword 全量更新关键词（由调用方先读取再修改字段）。
func (s *Store) UpdateKeyword(k *Keyword) error {
	now := nowUnix()
	_, err := s.db.Exec(
		`UPDATE keywords SET keyword = ?, intent = ?, target_url = ?, priority = ?, status = ?, locale = ?, updated_at = ?
		 WHERE id = ?`,
		k.Keyword, k.Intent, k.TargetURL, k.Priority, k.Status, k.Locale, now, k.ID,
	)
	if err != nil {
		if isUniqueErr(err) {
			return ErrConflict
		}
		return err
	}
	k.UpdatedAt = now
	return nil
}

// DeleteKeyword 删除关键词并将关联文章的 keyword_id 置 NULL（保留文章）。
func (s *Store) DeleteKeyword(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE articles SET keyword_id = NULL WHERE keyword_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM keywords WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// KeywordArticleCount 返回某关键词已生成的文章数。
func (s *Store) KeywordArticleCount(id int64) (int64, error) {
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM articles WHERE keyword_id = ?`, id).Scan(&n)
	return n, err
}

// CountKeywords 返回关键词总数。
func (s *Store) CountKeywords() (int64, error) {
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM keywords`).Scan(&n)
	return n, err
}

// BulkCreateKeywords 批量插入关键词（已存在的跳过），返回创建数与跳过数。
func (s *Store) BulkCreateKeywords(list []Keyword) (created, skipped int, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback() }()
	now := nowUnix()
	for _, k := range list {
		// 逐条插入，唯一冲突则跳过
		res, e := tx.Exec(
			`INSERT OR IGNORE INTO keywords(keyword, intent, target_url, priority, status, locale, created_at, updated_at)
			 VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
			k.Keyword, k.Intent, k.TargetURL, k.Priority, k.Status, k.Locale, now, now,
		)
		if e != nil {
			return 0, 0, fmt.Errorf("批量写入关键词失败: %w", e)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			created++
		} else {
			skipped++
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return created, skipped, nil
}

// KeywordsForBatch 按 ids 或状态选取待批量生成的关键词（保序）。
func (s *Store) KeywordsForBatch(ids []int64, status string, limit int) ([]Keyword, error) {
	out := make([]Keyword, 0)
	if len(ids) > 0 {
		for _, id := range ids {
			k, err := s.GetKeyword(id)
			if err != nil {
				if errors.Is(err, ErrNotFound) {
					continue
				}
				return nil, err
			}
			out = append(out, *k)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
		return out, nil
	}
	if status == "" {
		status = "active"
	}
	rows, err := s.db.Query(
		`SELECT id, keyword, intent, target_url, priority, status, locale, created_at, updated_at
		 FROM keywords WHERE status = ? ORDER BY priority DESC, id ASC LIMIT ?`, status, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k Keyword
		if err := rows.Scan(&k.ID, &k.Keyword, &k.Intent, &k.TargetURL, &k.Priority, &k.Status, &k.Locale, &k.CreatedAt, &k.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}
