package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

// Message is a chat message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatRequest is the upstream chat completion request.
type ChatRequest struct {
	Model       string
	Messages    []Message
	Temperature float64
	MaxTokens   int
	Stream      bool
}

func (c *Client) authHeader(req *http.Request) {
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
}

func truncateMsg(s string, max int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max]) + "..."
}

func upstreamError(body []byte, status int) error {
	var e struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &e) == nil {
		if e.Error != nil && e.Error.Message != "" {
			return fmt.Errorf("AI 服务返回错误（HTTP %d）：%s", status, truncateMsg(e.Error.Message, 300))
		}
		if e.Message != "" {
			return fmt.Errorf("AI 服务返回错误（HTTP %d）：%s", status, truncateMsg(e.Message, 300))
		}
	}
	return fmt.Errorf("AI 服务返回错误（HTTP %d）：%s", status, truncateMsg(string(body), 300))
}

type chatResponse struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"message"`
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"delta"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Chat sends a chat completion request. In stream mode deltas are forwarded to onDelta.
func (c *Client) Chat(ctx context.Context, req ChatRequest, onDelta func(string)) (string, error) {
	body := map[string]any{
		"model":       req.Model,
		"messages":    req.Messages,
		"temperature": req.Temperature,
		"max_tokens":  req.MaxTokens,
		"stream":      req.Stream,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", strings.NewReader(string(raw)))
	if err != nil {
		return "", fmt.Errorf("构造请求失败：%w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if req.Stream {
		httpReq.Header.Set("Accept", "text/event-stream")
	}
	c.authHeader(httpReq)

	resp, err := c.httpClient().Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("请求 AI 服务失败：%w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
		return "", upstreamError(body, resp.StatusCode)
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if !req.Stream || !strings.Contains(ct, "text/event-stream") {
		return parseNonStream(resp.Body, onDelta)
	}
	return c.parseStream(resp.Body, onDelta)
}

func parseNonStream(body io.Reader, onDelta func(string)) (string, error) {
	data, err := io.ReadAll(io.LimitReader(body, 8*1024*1024))
	if err != nil {
		return "", fmt.Errorf("读取响应失败：%w", err)
	}
	var cr chatResponse
	if err := json.Unmarshal(data, &cr); err != nil {
		return "", fmt.Errorf("解析响应失败：%w", err)
	}
	if cr.Error != nil && cr.Error.Message != "" {
		return "", fmt.Errorf("AI 服务返回错误：%s", truncateMsg(cr.Error.Message, 300))
	}
	if len(cr.Choices) == 0 {
		return "", fmt.Errorf("AI 服务未返回任何内容")
	}
	out := cr.Choices[0].Message.Content
	if strings.TrimSpace(out) == "" {
		if cr.Choices[0].FinishReason == "length" {
			return "", fmt.Errorf("AI 输出被 max_tokens 截断（推理型模型会先消耗额度进行思考）；请在「设置 → AI 配置」中将 max_tokens 提高到 16384 或更高")
		}
		return "", fmt.Errorf("AI 服务返回内容为空")
	}
	if onDelta != nil {
		onDelta(out)
	}
	return out, nil
}
