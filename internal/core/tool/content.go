package tool

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// DefaultContentBudget is the default model-visible preview size.
const DefaultContentBudget = 4000

var secretKeyRe = regexp.MustCompile(`(?i)("?(password|token|secret|api[_-]?key)"?\s*[:=]\s*")[^"\s]+("?)`)

// NormalizeResultContent converts a result into plain text for the model.
func NormalizeResultContent(r Result) string {
	if r.Content != "" {
		return r.Content
	}
	if r.Kind == "error" {
		if r.Message != "" {
			return "Tool execution failed: " + r.Message
		}
		return "Tool execution failed"
	}
	if r.Data == nil {
		return ""
	}
	b, err := json.Marshal(r.Data)
	if err != nil {
		return fmt.Sprintf("%v", r.Data)
	}
	return string(b)
}

// SanitizeContent removes obvious secrets and stack-trace noise.
func SanitizeContent(s string) string {
	s = secretKeyRe.ReplaceAllString(s, `${1}***${3}`)
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		if strings.Contains(trimmed, "goroutine ") && strings.Contains(l, "runtime/") {
			continue
		}
		if strings.HasPrefix(trimmed, "panic:") && strings.Contains(l, "runtime/debug") {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// PreviewContent returns a safe model-visible preview and whether it was externalized.
func PreviewContent(raw string, budget int) (preview string, external bool) {
	raw = SanitizeContent(raw)
	if budget <= 0 {
		budget = DefaultContentBudget
	}
	if utf8.RuneCountInString(raw) <= budget {
		return raw, false
	}
	runes := []rune(raw)
	preview = string(runes[:budget]) + "\n... (content externalized as artifact)"
	return preview, true
}
