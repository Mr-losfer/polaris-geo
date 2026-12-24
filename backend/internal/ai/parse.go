package ai

import (
	"encoding/json"
	"strings"
)

// FAQItem is a question/answer pair.
type FAQItem struct {
	Q string `json:"q"`
	A string `json:"a"`
}

// ParsedOutput is the normalized content extracted from model output.
type ParsedOutput struct {
	Title           string
	Slug            string
	MetaDescription string
	Excerpt         string
	ContentMD       string
	FAQ             []FAQItem
	TargetURL       string
	ParseError      string
}

type rawOutput struct {
	Title           string    `json:"title"`
	Slug            string    `json:"slug"`
	MetaDescription string    `json:"meta_description"`
	Excerpt         string    `json:"excerpt"`
	ContentMD       string    `json:"content_md"`
	FAQ             []FAQItem `json:"faq"`
	TargetURL       string    `json:"target_url"`
}

func sliceBraces(s string) (string, bool) {
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		return s[start : end+1], true
	}
	return "", false
}

func decodeRawOutput(raw string) (*rawOutput, bool) {
	candidates := []string{raw}
	if f := StripFence(raw); f != raw && f != "" {
		candidates = append(candidates, f)
	}
	if b, ok := sliceBraces(raw); ok {
		candidates = append(candidates, b)
		if fb := StripFence(b); fb != b && fb != "" {
			candidates = append(candidates, fb)
		}
	}
	for _, c := range candidates {
		var out rawOutput
		if err := json.Unmarshal([]byte(c), &out); err == nil && strings.TrimSpace(out.ContentMD) != "" {
			return &out, true
		}
	}
	return nil, false
}

func normalizeFAQ(items []FAQItem) []FAQItem {
	out := make([]FAQItem, 0, len(items))
	for _, it := range items {
		q := strings.TrimSpace(it.Q)
		a := strings.TrimSpace(it.A)
		if q == "" || a == "" {
			continue
		}
		out = append(out, FAQItem{Q: q, A: a})
	}
	return out
}

// ParseOutput parses model output into an article. It never fails: when JSON
// extraction fails, the raw text is kept as content_md and ParseError explains why.
func ParseOutput(raw, keyword string) ParsedOutput {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
	keyword = strings.TrimSpace(keyword)
	if out, ok := decodeRawOutput(raw); ok {
		p := ParsedOutput{
			Title:           strings.TrimSpace(out.Title),
			Slug:            CleanSlug(out.Slug),
			MetaDescription: strings.TrimSpace(out.MetaDescription),
			Excerpt:         strings.TrimSpace(out.Excerpt),
			ContentMD:       strings.TrimSpace(out.ContentMD),
			FAQ:             normalizeFAQ(out.FAQ),
			TargetURL:       strings.TrimSpace(out.TargetURL),
		}
		if p.Title == "" {
			p.Title = keyword
		}
		if p.Excerpt == "" {
			p.Excerpt = PlainExcerpt(p.ContentMD, 100)
		}
		if p.MetaDescription == "" {
			p.MetaDescription = TruncateRunes(p.Excerpt, 155)
		}
		p.MetaDescription = TruncateRunes(p.MetaDescription, 155)
		return p
	}
	content := raw
	excerpt := PlainExcerpt(content, 100)
	return ParsedOutput{
		Title:           keyword,
		Slug:            "",
		MetaDescription: TruncateRunes(excerpt, 155),
		Excerpt:         excerpt,
		ContentMD:       content,
		FAQ:             []FAQItem{},
		ParseError:      "模型输出不是合法 JSON，已降级为纯文本正文保存，请手动编辑修正",
	}
}
