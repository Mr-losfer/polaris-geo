package ai

import (
	"bytes"
	"sync"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

var (
	mdOnce     sync.Once
	mdRenderer goldmark.Markdown
)

func markdownEngine() goldmark.Markdown {
	mdOnce.Do(func() {
		// GFM tables/strikethrough/task lists; unsafe HTML is intentionally NOT enabled.
		mdRenderer = goldmark.New(goldmark.WithExtensions(extension.GFM))
	})
	return mdRenderer
}

// RenderMarkdown renders Markdown to safe HTML using goldmark + GFM.
// Raw HTML in Markdown is omitted (no WithUnsafe), preventing XSS.
func RenderMarkdown(md string) string {
	var buf bytes.Buffer
	if err := markdownEngine().Convert([]byte(md), &buf); err != nil {
		return ""
	}
	return buf.String()
}
