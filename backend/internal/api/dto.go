package api

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/ai"
	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

func timeStr(ts int64) string {
	if ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).UTC().Format(time.RFC3339)
}

func nullTimeStr(ns sql.NullInt64) *string {
	if !ns.Valid || ns.Int64 <= 0 {
		return nil
	}
	s := time.Unix(ns.Int64, 0).UTC().Format(time.RFC3339)
	return &s
}

func nullIntPtr(ns sql.NullInt64) *int64 {
	if !ns.Valid {
		return nil
	}
	v := ns.Int64
	return &v
}

func maskSecret(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return "••••"
	}
	return s[:3] + "…" + s[len(s)-4:]
}

func keepSecretInput(in, current string) bool {
	if in == "" {
		return true
	}
	if in == "••••" {
		return true
	}
	if current != "" && in == maskSecret(current) {
		return true
	}
	return false
}

type userDTO struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	CreatedAt string `json:"created_at"`
}

func toUserDTO(u *store.User) userDTO {
	return userDTO{ID: u.ID, Username: u.Username, Role: u.Role, CreatedAt: timeStr(u.CreatedAt)}
}

type keywordDTO struct {
	ID           int64  `json:"id"`
	Keyword      string `json:"keyword"`
	Intent       string `json:"intent"`
	TargetURL    string `json:"target_url"`
	Priority     int    `json:"priority"`
	Status       string `json:"status"`
	Locale       string `json:"locale"`
	ArticleCount int64  `json:"article_count"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

func toKeywordDTO(k *store.Keyword, articleCount int64) keywordDTO {
	return keywordDTO{
		ID: k.ID, Keyword: k.Keyword, Intent: k.Intent, TargetURL: k.TargetURL,
		Priority: k.Priority, Status: k.Status, Locale: k.Locale, ArticleCount: articleCount,
		CreatedAt: timeStr(k.CreatedAt), UpdatedAt: timeStr(k.UpdatedAt),
	}
}

type articleListItemDTO struct {
	ID             int64   `json:"id"`
	Title          string  `json:"title"`
	Slug           string  `json:"slug"`
	Keyword        string  `json:"keyword"`
	KeywordID      *int64  `json:"keyword_id"`
	Status         string  `json:"status"`
	WordCount      int     `json:"word_count"`
	ReadingMinutes int     `json:"reading_minutes"`
	Model          string  `json:"model"`
	TargetURL      string  `json:"target_url"`
	Views          int64   `json:"views"`
	Clicks         int64   `json:"clicks"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
	PublishedAt    *string `json:"published_at"`
}

type articleDTO struct {
	articleListItemDTO
	MetaDescription string       `json:"meta_description"`
	Excerpt         string       `json:"excerpt"`
	ContentMD       string       `json:"content_md"`
	ContentHTML     string       `json:"content_html"`
	FAQ             []ai.FAQItem `json:"faq"`
	SchemaJSON      any          `json:"schema_json"`
	Error           string       `json:"error"`
}

func parseFAQ(faqJSON string) []ai.FAQItem {
	out := make([]ai.FAQItem, 0)
	if strings.TrimSpace(faqJSON) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(faqJSON), &out); err != nil || out == nil {
		return make([]ai.FAQItem, 0)
	}
	return out
}

func parseSchema(schemaJSON string) any {
	var out any
	if strings.TrimSpace(schemaJSON) == "" {
		return map[string]any{}
	}
	if err := json.Unmarshal([]byte(schemaJSON), &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func marshalFAQ(items []ai.FAQItem) string {
	if items == nil {
		items = []ai.FAQItem{}
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func toArticleListItem(a *store.ArticleWithStats) articleListItemDTO {
	return articleListItemDTO{
		ID: a.ID, Title: a.Title, Slug: a.Slug, Keyword: a.Keyword, KeywordID: nullIntPtr(a.KeywordID),
		Status: a.Status, WordCount: a.WordCount, ReadingMinutes: a.ReadingMinutes, Model: a.Model,
		TargetURL: a.TargetURL, Views: a.Views, Clicks: a.Clicks,
		CreatedAt: timeStr(a.CreatedAt), UpdatedAt: timeStr(a.UpdatedAt), PublishedAt: nullTimeStr(a.PublishedAt),
	}
}

func toArticleDTO(a *store.ArticleWithStats) articleDTO {
	return articleDTO{
		articleListItemDTO: toArticleListItem(a),
		MetaDescription:    a.MetaDescription,
		Excerpt:            a.Excerpt,
		ContentMD:          a.ContentMD,
		ContentHTML:        a.ContentHTML,
		FAQ:                parseFAQ(a.FAQJSON),
		SchemaJSON:         parseSchema(a.SchemaJSON),
		Error:              a.Error,
	}
}

type linkDTO struct {
	ID           int64   `json:"id"`
	Slug         string  `json:"slug"`
	TargetURL    string  `json:"target_url"`
	Title        string  `json:"title"`
	RedirectType int     `json:"redirect_type"`
	UTMSource    string  `json:"utm_source"`
	UTMMedium    string  `json:"utm_medium"`
	UTMCampaign  string  `json:"utm_campaign"`
	Status       string  `json:"status"`
	ExpiresAt    *string `json:"expires_at"`
	Clicks       int64   `json:"clicks"`
	LastClickAt  *string `json:"last_click_at"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

func toLinkDTO(l *store.Link) linkDTO {
	return linkDTO{
		ID: l.ID, Slug: l.Slug, TargetURL: l.TargetURL, Title: l.Title, RedirectType: l.RedirectType,
		UTMSource: l.UTMSource, UTMMedium: l.UTMMedium, UTMCampaign: l.UTMCampaign, Status: l.Status,
		ExpiresAt: nullTimeStr(l.ExpiresAt), Clicks: l.Clicks, LastClickAt: nullTimeStr(l.LastClickAt),
		CreatedAt: timeStr(l.CreatedAt), UpdatedAt: timeStr(l.UpdatedAt),
	}
}

type jobDTO struct {
	ID         int64          `json:"id"`
	Type       string         `json:"type"`
	Status     string         `json:"status"`
	Progress   int            `json:"progress"`
	Message    string         `json:"message"`
	Result     map[string]any `json:"result,omitempty"`
	CreatedAt  string         `json:"created_at"`
	FinishedAt *string        `json:"finished_at"`
}

func toJobDTO(j *store.Job) jobDTO {
	dto := jobDTO{
		ID: j.ID, Type: j.Type, Status: j.Status, Progress: j.Progress, Message: j.Message,
		CreatedAt: timeStr(j.CreatedAt), FinishedAt: nullTimeStr(j.FinishedAt),
	}
	if j.PayloadJSON != "" && j.PayloadJSON != "{}" {
		var result map[string]any
		if json.Unmarshal([]byte(j.PayloadJSON), &result) == nil && len(result) > 0 {
			dto.Result = result
		}
	}
	return dto
}
