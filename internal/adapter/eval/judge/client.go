// Package evaljudge implements an OpenAI-compatible LLM-as-Judge client.
package evaljudge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"numen/internal/core/eval"
)

// Client scores quality dimensions through an OpenAI-compatible endpoint.
type Client struct {
	BaseURL    string
	APIKey     string
	Model      string
	Samples    int
	HTTPClient *http.Client
}

// Enabled reports whether judge credentials and model are configured.
func (c *Client) Enabled() bool {
	return c.BaseURL != "" && c.Model != ""
}

// Score runs multiple samples and returns the per-dimension median.
func (c *Client) Score(ctx context.Context, tc eval.GoldenCase, o eval.RunOutcome) (*eval.JudgeScore, error) {
	samples := c.Samples
	if samples <= 0 {
		samples = 3
	}
	var shots []eval.JudgeScore
	for i := 0; i < samples; i++ {
		s, err := c.scoreOnce(ctx, tc, o)
		if err == nil && s != nil {
			shots = append(shots, *s)
		}
	}
	if len(shots) == 0 {
		return nil, fmt.Errorf("no judge samples")
	}
	median := eval.MedianJudge(shots)
	return &median, nil
}

func (c *Client) scoreOnce(ctx context.Context, tc eval.GoldenCase, o eval.RunOutcome) (*eval.JudgeScore, error) {
	prompt := fmt.Sprintf(`你是严格的 AI 对话质量评审员。根据信息为 Agent 回复打分，只返回 JSON。
【用户消息】%s
【Agent 调用的工具】%s
【Agent 回复】%s
请按以下维度打分（1-5 整数，不适用填 null）：
- relevance: 回复与用户意图的相关程度
- persona_consistency: 与角色设定的一致程度（无角色填 null）
- tool_usage: 工具使用的必要性与正确性（未调用工具填 null）
- overall: 综合质量
只返回 JSON，例如：{"relevance":4,"persona_consistency":5,"tool_usage":null,"overall":4}`,
		tc.UserMessage, strings.Join(o.ToolNames(), ", "), o.FinalContent)

	body := map[string]any{
		"model":       c.Model,
		"temperature": 0,
		"messages": []map[string]any{
			{"role": "user", "content": prompt},
		},
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("judge endpoint returned %s", resp.Status)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Choices) == 0 {
		return nil, fmt.Errorf("judge returned no choices")
	}
	return parseScore(stripFence(out.Choices[0].Message.Content))
}

func parseScore(s string) (*eval.JudgeScore, error) {
	var raw struct {
		Relevance          *int `json:"relevance"`
		PersonaConsistency *int `json:"persona_consistency"`
		ToolUsage          *int `json:"tool_usage"`
		Overall            *int `json:"overall"`
	}
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return nil, err
	}
	return &eval.JudgeScore{
		Relevance:          raw.Relevance,
		PersonaConsistency: raw.PersonaConsistency,
		ToolUsage:          raw.ToolUsage,
		Overall:            raw.Overall,
	}, nil
}

func stripFence(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "```") {
		if i := strings.IndexByte(t, '\n'); i >= 0 {
			t = t[i+1:]
		}
		t = strings.TrimSuffix(t, "```")
	}
	i := strings.IndexByte(t, '{')
	j := strings.LastIndexByte(t, '}')
	if i >= 0 && j > i {
		return t[i : j+1]
	}
	return t
}
