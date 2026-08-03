package web

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"numen/internal/core/tool"
)

const defaultMaxBytes = 1 << 20

// FetchToolHandler fetches a URL and returns its text body.
type FetchToolHandler struct {
	Client *http.Client
}

func (h *FetchToolHandler) Name() string { return "web_fetch" }

func (h *FetchToolHandler) Risk() tool.RiskLevel { return tool.RiskMedium }

func (h *FetchToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "web_fetch",
		Description: "Fetch a URL over HTTP(S) and return its body as text.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url":      map[string]any{"type": "string", "description": "http or https URL"},
				"maxBytes": map[string]any{"type": "integer", "description": "Optional body size cap", "minimum": 1},
			},
			"required": []any{"url"},
		},
		RiskLevel:        tool.RiskMedium,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *FetchToolHandler) Run(ctx context.Context, input map[string]any) tool.Result {
	url, _ := input["url"].(string)
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return tool.Error(tool.KindInvalid, "INVALID_URL", "url must start with http:// or https://")
	}
	maxBytes := int64(defaultMaxBytes)
	if n, ok := intValue(input["maxBytes"]); ok && n > 0 {
		maxBytes = n
	}
	client := h.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return tool.Error(tool.KindInvalid, "INVALID_URL", err.Error())
	}
	resp, err := client.Do(req)
	if err != nil {
		return tool.Error(tool.KindToolError, "FETCH_FAILED", err.Error())
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return tool.Error(tool.KindToolError, "FETCH_FAILED", err.Error())
	}
	if int64(len(body)) > maxBytes {
		return tool.Error(tool.KindInvalid, "SIZE_LIMIT", "body exceeds maxBytes")
	}
	return tool.Success(map[string]any{
		"url":     url,
		"status":  resp.StatusCode,
		"size":    len(body),
		"content": string(body),
	})
}

func intValue(v any) (int64, bool) {
	switch t := v.(type) {
	case float64:
		return int64(t), true
	case float32:
		return int64(t), true
	case int:
		return int64(t), true
	case int64:
		return t, true
	default:
		return 0, false
	}
}
