package ai

import (
	"encoding/json"
	"strings"
	"time"
)

// SchemaInput carries the fields used to build JSON-LD.
type SchemaInput struct {
	Title       string
	Description string
	Slug        string
	SiteURL     string
	SiteName    string
	Brand       string
	Author      string
	Language    string
	Keyword     string
	TargetURL   string
	FAQ         []FAQItem
	PublishedAt int64
	UpdatedAt   int64
}

// BuildSchema builds the JSON-LD object: Article + FAQPage + BreadcrumbList.
func BuildSchema(in SchemaInput) map[string]any {
	site := strings.TrimRight(strings.TrimSpace(in.SiteURL), "/")
	canonical := "/blog/" + in.Slug
	if site != "" {
		canonical = site + canonical
	}
	homeURL := site
	if homeURL == "" {
		homeURL = "/"
	}
	siteName := strings.TrimSpace(in.SiteName)
	if siteName == "" {
		siteName = strings.TrimSpace(in.Brand)
	}
	if siteName == "" {
		siteName = "Polaris GEO"
	}
	author := strings.TrimSpace(in.Author)
	if author == "" {
		author = strings.TrimSpace(in.Brand)
	}
	if author == "" {
		author = siteName
	}
	lang := strings.TrimSpace(in.Language)
	if lang == "" {
		lang = "zh-CN"
	}
	pub := in.PublishedAt
	if pub == 0 {
		pub = in.UpdatedAt
	}
	if pub == 0 {
		pub = time.Now().Unix()
	}
	mod := in.UpdatedAt
	if mod == 0 {
		mod = pub
	}
	section := strings.TrimSpace(in.Keyword)
	if section == "" {
		section = "GEO"
	}
	desc := strings.TrimSpace(in.Description)
	title := strings.TrimSpace(in.Title)

	publisher := map[string]any{
		"@type": "Organization",
		"name":  siteName,
	}
	if site != "" {
		publisher["url"] = site
	}

	article := map[string]any{
		"@type":            "Article",
		"@id":              canonical + "#article",
		"headline":         title,
		"description":      desc,
		"datePublished":    time.Unix(pub, 0).UTC().Format(time.RFC3339),
		"dateModified":     time.Unix(mod, 0).UTC().Format(time.RFC3339),
		"inLanguage":       lang,
		"articleSection":   section,
		"keywords":         section,
		"author":           map[string]any{"@type": "Person", "name": author},
		"publisher":        publisher,
		"mainEntityOfPage": map[string]any{"@type": "WebPage", "@id": canonical},
		"url":              canonical,
	}

	graph := []any{article}

	if faq := normalizeFAQ(in.FAQ); len(faq) > 0 {
		entities := make([]any, 0, len(faq))
		for _, f := range faq {
			entities = append(entities, map[string]any{
				"@type": "Question",
				"name":  f.Q,
				"acceptedAnswer": map[string]any{
					"@type": "Answer",
					"text":  f.A,
				},
			})
		}
		graph = append(graph, map[string]any{
			"@type":      "FAQPage",
			"@id":        canonical + "#faq",
			"mainEntity": entities,
		})
	}

	graph = append(graph, map[string]any{
		"@type": "BreadcrumbList",
		"@id":   canonical + "#breadcrumb",
		"itemListElement": []any{
			map[string]any{"@type": "ListItem", "position": 1, "name": siteName, "item": homeURL},
			map[string]any{"@type": "ListItem", "position": 2, "name": "博客", "item": homeURL + "/blog"},
			map[string]any{"@type": "ListItem", "position": 3, "name": title, "item": canonical},
		},
	})

	return map[string]any{
		"@context": "https://schema.org",
		"@graph":   graph,
	}
}

// MarshalSchema serializes BuildSchema output to compact JSON.
func MarshalSchema(in SchemaInput) string {
	b, err := json.Marshal(BuildSchema(in))
	if err != nil {
		return ""
	}
	return string(b)
}
