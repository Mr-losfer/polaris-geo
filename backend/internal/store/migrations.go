package store

import "fmt"

// migrationStatements 是完整幂等 DDL（与 docs/CONTRACT.md 第 4 节字段保持一致）。
var migrationStatements = []string{
	`CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'admin',
		created_at INTEGER NOT NULL,
		last_login_at INTEGER
	)`,
	`CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS keywords (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		keyword TEXT NOT NULL UNIQUE,
		intent TEXT NOT NULL DEFAULT 'informational',
		target_url TEXT NOT NULL DEFAULT '',
		priority INTEGER NOT NULL DEFAULT 50,
		status TEXT NOT NULL DEFAULT 'active',
		locale TEXT NOT NULL DEFAULT 'zh-CN',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS articles (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		keyword_id INTEGER REFERENCES keywords(id) ON DELETE SET NULL,
		keyword TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL DEFAULT '',
		slug TEXT NOT NULL UNIQUE,
		meta_description TEXT NOT NULL DEFAULT '',
		excerpt TEXT NOT NULL DEFAULT '',
		content_md TEXT NOT NULL DEFAULT '',
		content_html TEXT NOT NULL DEFAULT '',
		faq_json TEXT NOT NULL DEFAULT '[]',
		schema_json TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'draft',
		model TEXT NOT NULL DEFAULT '',
		word_count INTEGER NOT NULL DEFAULT 0,
		reading_minutes INTEGER NOT NULL DEFAULT 0,
		target_url TEXT NOT NULL DEFAULT '',
		error TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		published_at INTEGER
	)`,
	`CREATE TABLE IF NOT EXISTS links (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		slug TEXT NOT NULL UNIQUE,
		target_url TEXT NOT NULL,
		title TEXT NOT NULL DEFAULT '',
		redirect_type INTEGER NOT NULL DEFAULT 302,
		utm_source TEXT NOT NULL DEFAULT '',
		utm_medium TEXT NOT NULL DEFAULT '',
		utm_campaign TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'active',
		expires_at INTEGER,
		clicks INTEGER NOT NULL DEFAULT 0,
		last_click_at INTEGER,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS visits (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		ts INTEGER NOT NULL,
		event TEXT NOT NULL DEFAULT 'pageview',
		path TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL DEFAULT '',
		referer TEXT NOT NULL DEFAULT '',
		source TEXT NOT NULL DEFAULT 'direct',
		engine TEXT NOT NULL DEFAULT '',
		device TEXT NOT NULL DEFAULT 'desktop',
		visitor_id TEXT NOT NULL DEFAULT '',
		session_id TEXT NOT NULL DEFAULT '',
		ip_hash TEXT NOT NULL DEFAULT '',
		ua TEXT NOT NULL DEFAULT '',
		country TEXT NOT NULL DEFAULT '',
		article_id INTEGER,
		link_id INTEGER,
		meta_json TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS jobs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		type TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending',
		progress INTEGER NOT NULL DEFAULT 0,
		message TEXT NOT NULL DEFAULT '',
		payload_json TEXT NOT NULL DEFAULT '{}',
		created_at INTEGER NOT NULL,
		finished_at INTEGER
	)`,
	`CREATE TABLE IF NOT EXISTS update_history (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		from_version TEXT NOT NULL DEFAULT '',
		to_version TEXT NOT NULL DEFAULT '',
		mode TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'running',
		message TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS audit_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER,
		action TEXT NOT NULL,
		detail TEXT NOT NULL DEFAULT '',
		ip TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS submission_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		engine TEXT NOT NULL,
		url TEXT NOT NULL,
		article_id INTEGER,
		mode TEXT NOT NULL DEFAULT 'auto',
		status TEXT NOT NULL,
		http_status INTEGER NOT NULL DEFAULT 0,
		submitted_count INTEGER NOT NULL DEFAULT 0,
		message TEXT NOT NULL DEFAULT '',
		response_json TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS verify_files (
		name TEXT PRIMARY KEY,
		content BLOB NOT NULL,
		content_type TEXT NOT NULL,
		size INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,

	`CREATE INDEX IF NOT EXISTS idx_submission_logs_created_at ON submission_logs(created_at)`,
	`CREATE INDEX IF NOT EXISTS idx_submission_logs_engine_ts ON submission_logs(engine, created_at)`,
	`CREATE INDEX IF NOT EXISTS idx_submission_logs_url_engine ON submission_logs(url, engine, created_at)`,
	`CREATE INDEX IF NOT EXISTS idx_visits_ts ON visits(ts)`,
	`CREATE INDEX IF NOT EXISTS idx_visits_event_ts ON visits(event, ts)`,
	`CREATE INDEX IF NOT EXISTS idx_visits_source_ts ON visits(source, ts)`,
	`CREATE INDEX IF NOT EXISTS idx_visits_article_id ON visits(article_id)`,
	`CREATE INDEX IF NOT EXISTS idx_visits_link_id ON visits(link_id)`,
	`CREATE INDEX IF NOT EXISTS idx_articles_status_published ON articles(status, published_at)`,
	`CREATE INDEX IF NOT EXISTS idx_articles_keyword_id ON articles(keyword_id)`,
	`CREATE INDEX IF NOT EXISTS idx_links_slug ON links(slug)`,
	`CREATE INDEX IF NOT EXISTS idx_jobs_created ON jobs(created_at)`,
	`CREATE INDEX IF NOT EXISTS idx_update_history_created ON update_history(created_at)`,
}

func (s *Store) migrate() error {
	for i, stmt := range migrationStatements {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("执行数据库迁移失败（第 %d 条）: %w", i+1, err)
		}
	}
	return nil
}
