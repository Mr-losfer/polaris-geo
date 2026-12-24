package store

import (
	"database/sql"
	"errors"
	"strings"
)

const articleColumns = `a.id, a.keyword_id, a.keyword, a.title, a.slug, a.meta_description, a.excerpt,
	a.content_md, a.content_html, a.faq_json, a.schema_json, a.status, a.model, a.word_count,
	a.reading_minutes, a.target_url, a.error, a.created_at, a.updated_at, a.published_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanArticle(sc rowScanner, extra ...any) (*ArticleWithStats, error) {
	var a ArticleWithStats
	dest := []any{
		&a.ID, &a.KeywordID, &a.Keyword, &a.Title, &a.Slug, &a.MetaDescription, &a.Excerpt,
		&a.ContentMD, &a.ContentHTML, &a.FAQJSON, &a.SchemaJSON, &a.Status, &a.Model, &a.WordCount,
		&a.ReadingMinutes, &a.TargetURL, &a.Error, &a.CreatedAt, &a.UpdatedAt, &a.PublishedAt,
	}
	dest = append(dest, extra...)
	if err := sc.Scan(dest...); err != nil {
		return nil, err
	}
	return &a, nil
}

// ListArticles 分页查询文章，带浏览量与点击数。
func (s *Store) ListArticles(q, status string, keywordID int64, page, pageSize int) ([]ArticleWithStats, int64, error) {
	where := []string{"1=1"}
	args := []any{}
	if q = strings.TrimSpace(q); q != "" {
		where = append(where, "(a.title LIKE ? OR a.keyword LIKE ?)")
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	if status = strings.TrimSpace(status); status != "" {
		where = append(where, "a.status = ?")
		args = append(args, status)
	}
	if keywordID > 0 {
		where = append(where, "a.keyword_id = ?")
		args = append(args, keywordID)
	}
	cond := strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM articles a WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	query := `SELECT ` + articleColumns + `,
		(SELECT COUNT(*) FROM visits v WHERE v.article_id = a.id AND v.event = 'pageview') AS views,
		(SELECT COUNT(*) FROM visits v WHERE v.article_id = a.id AND v.event = 'click') AS clicks
		FROM articles a WHERE ` + cond + ` ORDER BY a.created_at DESC, a.id DESC LIMIT ? OFFSET ?`
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]ArticleWithStats, 0)
	for rows.Next() {
		var views, clicks int64
		a, err := scanArticle(rows, &views, &clicks)
		if err != nil {
			return nil, 0, err
		}
		a.Views = views
		a.Clicks = clicks
		items = append(items, *a)
	}
	return items, total, rows.Err()
}

// GetArticle 按 ID 查询文章（带统计）。
func (s *Store) GetArticle(id int64) (*ArticleWithStats, error) {
	query := `SELECT ` + articleColumns + `,
		(SELECT COUNT(*) FROM visits v WHERE v.article_id = a.id AND v.event = 'pageview') AS views,
		(SELECT COUNT(*) FROM visits v WHERE v.article_id = a.id AND v.event = 'click') AS clicks
		FROM articles a WHERE a.id = ?`
	var views, clicks int64
	a, err := scanArticle(s.db.QueryRow(query, id), &views, &clicks)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	a.Views = views
	a.Clicks = clicks
	return a, nil
}

// CreateArticle 创建文章并回填 ID 与时间。
func (s *Store) CreateArticle(a *Article) error {
	now := nowUnix()
	a.CreatedAt = now
	a.UpdatedAt = now
	if a.Status == "published" && !a.PublishedAt.Valid {
		a.PublishedAt = sql.NullInt64{Int64: now, Valid: true}
	}
	res, err := s.db.Exec(
		`INSERT INTO articles(keyword_id, keyword, title, slug, meta_description, excerpt, content_md,
		 content_html, faq_json, schema_json, status, model, word_count, reading_minutes, target_url,
		 error, created_at, updated_at, published_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.KeywordID, a.Keyword, a.Title, a.Slug, a.MetaDescription, a.Excerpt, a.ContentMD,
		a.ContentHTML, a.FAQJSON, a.SchemaJSON, a.Status, a.Model, a.WordCount, a.ReadingMinutes, a.TargetURL,
		a.Error, a.CreatedAt, a.UpdatedAt, a.PublishedAt,
	)
	if err != nil {
		if isUniqueErr(err) {
			return ErrConflict
		}
		return err
	}
	id, _ := res.LastInsertId()
	a.ID = id
	return nil
}

// UpdateArticle 全量更新文章（由调用方先读取再修改字段）。
func (s *Store) UpdateArticle(a *Article) error {
	a.UpdatedAt = nowUnix()
	_, err := s.db.Exec(
		`UPDATE articles SET keyword_id = ?, keyword = ?, title = ?, slug = ?, meta_description = ?,
		 excerpt = ?, content_md = ?, content_html = ?, faq_json = ?, schema_json = ?, status = ?,
		 model = ?, word_count = ?, reading_minutes = ?, target_url = ?, error = ?, updated_at = ?,
		 published_at = ? WHERE id = ?`,
		a.KeywordID, a.Keyword, a.Title, a.Slug, a.MetaDescription, a.Excerpt, a.ContentMD,
		a.ContentHTML, a.FAQJSON, a.SchemaJSON, a.Status, a.Model, a.WordCount, a.ReadingMinutes,
		a.TargetURL, a.Error, a.UpdatedAt, a.PublishedAt, a.ID,
	)
	if err != nil {
		if isUniqueErr(err) {
			return ErrConflict
		}
		return err
	}
	return nil
}

// DeleteArticle 删除文章。
func (s *Store) DeleteArticle(id int64) error {
	_, err := s.db.Exec(`DELETE FROM articles WHERE id = ?`, id)
	return err
}

// GetPublishedArticleBySlug 按 slug 查询已发布文章。
func (s *Store) GetPublishedArticleBySlug(slug string) (*Article, error) {
	query := `SELECT ` + articleColumns + ` FROM articles a WHERE a.slug = ? AND a.status = 'published'`
	a, err := scanArticle(s.db.QueryRow(query, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a.Article, nil
}

// ArticleSlugExists 判断 slug 是否已被占用（excludeID>0 时排除自身）。
func (s *Store) ArticleSlugExists(slug string, excludeID int64) (bool, error) {
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM articles WHERE slug = ? AND id <> ?`, slug, excludeID).Scan(&n)
	return n > 0, err
}

// FindArticleBySlug 任意状态按 slug 查询。
func (s *Store) FindArticleBySlug(slug string) (*Article, error) {
	query := `SELECT ` + articleColumns + ` FROM articles a WHERE a.slug = ?`
	a, err := scanArticle(s.db.QueryRow(query, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a.Article, nil
}

// CountArticles 返回文章总数。
func (s *Store) CountArticles() (int64, error) {
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM articles`).Scan(&n)
	return n, err
}

// CountPublishedArticles 返回已发布文章数。
func (s *Store) CountPublishedArticles() (int64, error) {
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM articles WHERE status = 'published'`).Scan(&n)
	return n, err
}

// RelatedArticles 返回相关文章（同关键词优先，其次最新发布），最多 limit 篇。
func (s *Store) RelatedArticles(excludeID int64, keyword string, limit int) ([]Article, error) {
	out := make([]Article, 0, limit)
	seen := map[int64]bool{}
	appendRows := func(rows *sql.Rows) error {
		defer rows.Close()
		for rows.Next() {
			a, err := scanArticle(rows)
			if err != nil {
				return err
			}
			if seen[a.ID] || len(out) >= limit {
				continue
			}
			seen[a.ID] = true
			out = append(out, a.Article)
		}
		return rows.Err()
	}
	if strings.TrimSpace(keyword) != "" {
		rows, err := s.db.Query(`SELECT `+articleColumns+` FROM articles a
			WHERE a.status = 'published' AND a.id <> ? AND a.keyword = ?
			ORDER BY a.published_at DESC, a.id DESC LIMIT ?`, excludeID, keyword, limit)
		if err != nil {
			return nil, err
		}
		if err := appendRows(rows); err != nil {
			return nil, err
		}
	}
	if len(out) < limit {
		rows, err := s.db.Query(`SELECT `+articleColumns+` FROM articles a
			WHERE a.status = 'published' AND a.id <> ?
			ORDER BY a.published_at DESC, a.id DESC LIMIT ?`, excludeID, limit+len(out))
		if err != nil {
			return nil, err
		}
		if err := appendRows(rows); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// LatestPublishedArticles 返回最新已发布文章（用于 llms.txt 等）。
func (s *Store) LatestPublishedArticles(limit int) ([]Article, error) {
	query := `SELECT ` + articleColumns + ` FROM articles a
		WHERE a.status = 'published' ORDER BY a.published_at DESC, a.id DESC LIMIT ?`
	rows, err := s.db.Query(query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Article, 0, limit)
	for rows.Next() {
		a, err := scanArticle(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a.Article)
	}
	return out, rows.Err()
}

// AllPublishedArticles 返回全部已发布文章（用于 sitemap）。
func (s *Store) AllPublishedArticles() ([]Article, error) {
	query := `SELECT ` + articleColumns + ` FROM articles a
		WHERE a.status = 'published' ORDER BY a.published_at DESC, a.id DESC`
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Article, 0)
	for rows.Next() {
		a, err := scanArticle(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a.Article)
	}
	return out, rows.Err()
}
