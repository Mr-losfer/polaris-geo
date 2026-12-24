package ai

import (
	"regexp"
	"strings"
	"unicode"
)

// CleanSlug converts arbitrary text into an ASCII kebab-case slug (max 60 chars).
func CleanSlug(s string) string {
	var sb strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			sb.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == ' ' || r == '.':
			if sb.Len() > 0 && !lastDash {
				sb.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(sb.String(), "-")
	if len(out) > 60 {
		out = strings.Trim(out[:60], "-")
	}
	return out
}

// CountWords counts CJK characters and Latin/other word tokens.
func CountWords(md string) (total, cjk, latin int) {
	inWord := false
	for _, r := range md {
		if unicode.Is(unicode.Han, r) {
			cjk++
			inWord = false
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if !inWord {
				latin++
				inWord = true
			}
			continue
		}
		inWord = false
	}
	return cjk + latin, cjk, latin
}

// ReadingMinutes estimates reading time: CJK 400 chars/min, Latin 200 words/min.
func ReadingMinutes(cjk, latin int) int {
	if cjk+latin == 0 {
		return 0
	}
	minutes := float64(cjk)/400.0 + float64(latin)/200.0
	n := int(minutes)
	if float64(n) < minutes {
		n++
	}
	if n < 1 {
		n = 1
	}
	return n
}

// TruncateRunes limits a string to max runes and appends an ellipsis when cut.
func TruncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(runes[:max-1]) + "…"
}

var (
	reMDHeading = regexp.MustCompile(`(?m)^\s{0,3}#{1,6}\s*`)
	reMDLink    = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	reMDSymbol  = regexp.MustCompile("[" + "`*_~>|#]+")
	reSpaces    = regexp.MustCompile(`\s+`)
)

// PlainExcerpt converts Markdown into compact plain text limited to max runes.
func PlainExcerpt(md string, max int) string {
	s := md
	// Remove fenced code blocks content fences markers
	s = strings.ReplaceAll(s, "```", " ")
	s = reMDHeading.ReplaceAllString(s, "")
	s = reMDLink.ReplaceAllString(s, "$1")
	s = reMDSymbol.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "-", " ")
	s = reSpaces.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	return TruncateRunes(s, max)
}

// StripFence removes a surrounding Markdown code fence if present.
func StripFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "```"); idx >= 0 {
			rest := s[idx:]
			if end := strings.Index(rest[3:], "```"); end >= 0 {
				return strings.TrimSpace(rest[3 : 3+end])
			}
		}
		return s
	}
	rest := s[3:]
	// skip language token line
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
		rest = rest[nl+1:]
	} else {
		return s
	}
	if idx := strings.Index(rest, "```"); idx >= 0 {
		rest = rest[:idx]
	}
	return strings.TrimSpace(rest)
}
