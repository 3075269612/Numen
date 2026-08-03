package tool_test

import (
	"strings"
	"testing"

	"numen/internal/core/tool"
)

func TestValidateSchemaRejectsUnknownKeywords(t *testing.T) {
	schema := map[string]any{
		"type":       "object",
		"properties": map[string]any{},
		"format":     "email",
	}
	if err := tool.ValidateSchema(schema); err == nil || !strings.Contains(err.Error(), "unsupported schema keyword") {
		t.Fatalf("expected unsupported keyword error, got %v", err)
	}
}

func TestValidateInputRequiredAndTypes(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"path": map[string]any{"type": "string"},
			"size": map[string]any{"type": "integer", "minimum": 1, "maximum": 10},
		},
		"required": []any{"path"},
	}
	if err := tool.ValidateInput(schema, map[string]any{"path": "a.txt", "size": 5}); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
	if err := tool.ValidateInput(schema, map[string]any{"size": 5}); err == nil {
		t.Fatal("missing required path accepted")
	}
	if err := tool.ValidateInput(schema, map[string]any{"path": "a.txt", "size": 11}); err == nil {
		t.Fatal("size above maximum accepted")
	}
	if err := tool.ValidateInput(schema, map[string]any{"path": 42}); err == nil {
		t.Fatal("wrong type accepted")
	}
}

func TestValidateInputEnumAndArray(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"op":   map[string]any{"type": "string", "enum": []any{"enable", "disable"}},
			"tags": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		},
	}
	if err := tool.ValidateInput(schema, map[string]any{"op": "install"}); err == nil {
		t.Fatal("enum violation accepted")
	}
	if err := tool.ValidateInput(schema, map[string]any{"tags": []any{"a", 1}}); err == nil {
		t.Fatal("array item type violation accepted")
	}
}
