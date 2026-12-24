package ai

import (
	"context"
	"errors"
	"strings"
)

// GenRequest holds article generation inputs.
type GenRequest struct {
	Keyword  string
	Title    string
	Angle    string
	Tone     string
	Length   string
	Brand    string
	SiteName string
	CTA      string
	Language string
}

// Generated is the final structured article content.
type Generated struct {
	ParsedOutput
	Model          string
	WordCount      int
	ReadingMinutes int
	ContentHTML    string
}

// Generator generates GEO articles with an OpenAI-compatible provider.
type Generator struct {
	Settings Settings
	Client   *Client
}

// NewGenerator creates a generator from AI settings.
func NewGenerator(s Settings) *Generator {
	return &Generator{
		Settings: s,
		Client:   NewClient(s.BaseURL, s.APIKey),
	}
}

// GenerateArticle requests the model, parses the JSON output (with plain-text
// fallback), renders Markdown and computes word stats. onDelta is optional and
// receives raw incremental text in stream mode.
func (g *Generator) GenerateArticle(ctx context.Context, req GenRequest, onDelta func(string)) (*Generated, error) {
	keyword := strings.TrimSpace(req.Keyword)
	if keyword == "" {
		return nil, errors.New("关键词不能为空")
	}
	model := strings.TrimSpace(g.Settings.Model)
	if model == "" {
		model = "gpt-4o-mini"
	}
	vars := PromptVars{
		Keyword:  keyword,
		Title:    req.Title,
		Brand:    req.Brand,
		SiteName: req.SiteName,
		Angle:    req.Angle,
		Tone:     req.Tone,
		Length:   LengthDescription(req.Length),
		CTA:      req.CTA,
	}
	system := RenderSystemPrompt(g.Settings.SystemPrompt, vars)
	user := BuildUserMessage(vars)
	messages := []Message{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}
	client := g.Client
	if client == nil {
		client = NewClient(g.Settings.BaseURL, g.Settings.APIKey)
	}
	content, err := client.Chat(ctx, ChatRequest{
		Model:       model,
		Messages:    messages,
		Temperature: g.Settings.Temperature,
		MaxTokens:   g.Settings.MaxTokens,
		Stream:      onDelta != nil,
	}, onDelta)
	if err != nil {
		return nil, err
	}
	parsed := ParseOutput(content, keyword)
	total, cjk, latin := CountWords(parsed.ContentMD)
	out := &Generated{
		ParsedOutput:   parsed,
		Model:          model,
		WordCount:      total,
		ReadingMinutes: ReadingMinutes(cjk, latin),
		ContentHTML:    RenderMarkdown(parsed.ContentMD),
	}
	return out, nil
}
