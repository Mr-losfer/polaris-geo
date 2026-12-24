package ai

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func (c *Client) parseStream(body io.Reader, onDelta func(string)) (string, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var sb strings.Builder
	finishReason := ""
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" {
			continue
		}
		if payload == "[DONE]" {
			break
		}
		var cr chatResponse
		if err := json.Unmarshal([]byte(payload), &cr); err != nil {
			continue
		}
		if cr.Error != nil && cr.Error.Message != "" {
			return "", fmt.Errorf("AI 服务返回错误：%s", truncateMsg(cr.Error.Message, 300))
		}
		if len(cr.Choices) == 0 {
			continue
		}
		if cr.Choices[0].FinishReason != "" {
			finishReason = cr.Choices[0].FinishReason
		}
		delta := cr.Choices[0].Delta.Content
		if delta == "" {
			delta = cr.Choices[0].Message.Content
		}
		if delta != "" {
			sb.WriteString(delta)
			if onDelta != nil {
				onDelta(delta)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("读取流式响应失败：%w", err)
	}
	out := sb.String()
	if strings.TrimSpace(out) == "" {
		if finishReason == "length" {
			return "", fmt.Errorf("AI 输出被 max_tokens 截断（推理型模型会先消耗额度进行思考）；请在「设置 → AI 配置」中将 max_tokens 提高到 16384 或更高")
		}
		return "", fmt.Errorf("AI 服务未返回任何内容")
	}
	return out, nil
}

// ListModels fetches available model IDs from GET {base}/models.
func (c *Client) ListModels(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("构造请求失败：%w", err)
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求模型列表失败：%w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, upstreamError(body, resp.StatusCode)
	}
	models := make([]string, 0)
	var wrapped struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &wrapped); err == nil && len(wrapped.Data) > 0 {
		seen := map[string]bool{}
		for _, m := range wrapped.Data {
			if m.ID != "" && !seen[m.ID] {
				seen[m.ID] = true
				models = append(models, m.ID)
			}
		}
		return models, nil
	}
	var arr []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &arr); err == nil && len(arr) > 0 {
		for _, m := range arr {
			if m.ID != "" {
				models = append(models, m.ID)
			}
		}
	}
	return models, nil
}
