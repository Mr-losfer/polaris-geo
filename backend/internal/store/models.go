package store

import "database/sql"

// User 对应 users 表。
type User struct {
	ID           int64
	Username     string
	PasswordHash string
	Role         string
	CreatedAt    int64
	LastLoginAt  sql.NullInt64
}

// Keyword 对应 keywords 表。
type Keyword struct {
	ID        int64
	Keyword   string
	Intent    string
	TargetURL string
	Priority  int
	Status    string
	Locale    string
	CreatedAt int64
	UpdatedAt int64
}

// KeywordWithCount 是带文章数的关键词列表项。
type KeywordWithCount struct {
	Keyword
	ArticleCount int64
}

// Article 对应 articles 表。
type Article struct {
	ID              int64
	KeywordID       sql.NullInt64
	Keyword         string
	Title           string
	Slug            string
	MetaDescription string
	Excerpt         string
	ContentMD       string
	ContentHTML     string
	FAQJSON         string
	SchemaJSON      string
	Status          string
	Model           string
	WordCount       int
	ReadingMinutes  int
	TargetURL       string
	Error           string
	CreatedAt       int64
	UpdatedAt       int64
	PublishedAt     sql.NullInt64
}

// ArticleWithStats 是带浏览/点击统计的文章列表项。
type ArticleWithStats struct {
	Article
	Views  int64
	Clicks int64
}

// Link 对应 links 表。
type Link struct {
	ID           int64
	Slug         string
	TargetURL    string
	Title        string
	RedirectType int
	UTMSource    string
	UTMMedium    string
	UTMCampaign  string
	Status       string
	ExpiresAt    sql.NullInt64
	Clicks       int64
	LastClickAt  sql.NullInt64
	CreatedAt    int64
	UpdatedAt    int64
}

// Visit 对应 visits 表。
type Visit struct {
	ID        int64
	Ts        int64
	Event     string
	Path      string
	Title     string
	Referer   string
	Source    string
	Engine    string
	Device    string
	VisitorID string
	SessionID string
	IPHash    string
	UA        string
	Country   string
	ArticleID sql.NullInt64
	LinkID    sql.NullInt64
	MetaJSON  string
}

// Job 对应 jobs 表。
type Job struct {
	ID          int64
	Type        string
	Status      string
	Progress    int
	Message     string
	PayloadJSON string
	CreatedAt   int64
	FinishedAt  sql.NullInt64
}

// UpdateHistory 对应 update_history 表。
type UpdateHistory struct {
	ID          int64
	FromVersion string
	ToVersion   string
	Mode        string
	Status      string
	Message     string
	CreatedAt   int64
}

// SubmissionLog 对应 submission_logs 表，记录每次向第三方引擎的提交结果。
type SubmissionLog struct {
	ID             int64
	Engine         string
	URL            string
	ArticleID      sql.NullInt64
	Mode           string
	Status         string
	HTTPStatus     int
	SubmittedCount int
	Message        string
	ResponseJSON   string
	CreatedAt      int64
}
