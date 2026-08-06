package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"numen/internal/core/memory"
)

const defaultTimeout = 30 * time.Second

// Client is an OpenAI-compatible embeddings and rerank client.
type Client struct {
	cfg  memory.SemanticConfig
	http *http.Client
}

// NewClient validates config and returns a semantic client.
func NewClient(cfg memory.SemanticConfig) (*Client, error) {
	cfg, err := cfg.Normalize()
	if err != nil {
		return nil, err
	}
	timeout, _ := time.ParseDuration(cfg.Timeout)
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: timeout}}, nil
}

func (c *Client) apiKey() string {
	if c.cfg.APIKeyEnv != "" {
		if v := os.Getenv(c.cfg.APIKeyEnv); v != "" {
			return v
		}
	}
	return c.cfg.APIKey
}

func (c *Client) endpoint(kind string) string {
	base := strings.TrimSuffix(c.cfg.BaseURL, "/")
	switch kind {
	case "embeddings":
		if strings.HasSuffix(base, "/embeddings") {
			return base
		}
		if strings.HasSuffix(base, "/v1") {
			return base + "/embeddings"
		}
		return base + "/v1/embeddings"
	case "rerank":
		if strings.HasSuffix(base, "/rerank") {
			return base
		}
		if strings.HasSuffix(base, "/v1") {
			return base + "/rerank"
		}
		return base + "/v1/rerank"
	default:
		return base
	}
}

// Embed produces embeddings for a batch of texts.
func (c *Client) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	body, _ := json.Marshal(map[string]any{
		"model": c.cfg.EmbeddingModel,
		"input": texts,
	})
	resp, err := c.do(ctx, c.endpoint("embeddings"), body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := c.checkStatus(resp); err != nil {
		return nil, err
	}
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, memory.ErrSemanticUnavailable
	}
	vectors := make([][]float32, len(texts))
	for _, d := range out.Data {
		if d.Index >= 0 && d.Index < len(vectors) {
			vectors[d.Index] = d.Embedding
		}
	}
	for _, v := range vectors {
		if len(v) == 0 {
			return nil, memory.ErrSemanticUnavailable
		}
	}
	return vectors, nil
}

// Rerank reorders documents relative to a query.
func (c *Client) Rerank(ctx context.Context, query string, documents []string, topN int) ([]memory.RerankScore, error) {
	if strings.TrimSpace(c.cfg.RerankModel) == "" || len(documents) == 0 {
		return nil, memory.ErrSemanticUnavailable
	}
	if topN <= 0 {
		topN = len(documents)
	}
	body, _ := json.Marshal(map[string]any{
		"model":     c.cfg.RerankModel,
		"query":     query,
		"documents": documents,
		"top_n":     topN,
	})
	resp, err := c.do(ctx, c.endpoint("rerank"), body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil, memory.ErrSemanticUnavailable
	}
	if err := c.checkStatus(resp); err != nil {
		return nil, err
	}
	var out struct {
		Results []struct {
			Index int     `json:"index"`
			Score float64 `json:"relevance_score"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, memory.ErrSemanticUnavailable
	}
	scores := make([]memory.RerankScore, 0, len(out.Results))
	for _, r := range out.Results {
		scores = append(scores, memory.RerankScore{Index: r.Index, Score: r.Score})
	}
	return scores, nil
}

func (c *Client) do(ctx context.Context, url string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, memory.ErrSemanticUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	if key := c.apiKey(); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, memory.ErrSemanticUnavailable
	}
	return resp, nil
}

func (c *Client) checkStatus(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return memory.ErrSemanticUnavailable
}

// IsUnavailable reports whether err is a semantic availability failure.
func IsUnavailable(err error) bool {
	return errors.Is(err, memory.ErrSemanticUnavailable)
}
