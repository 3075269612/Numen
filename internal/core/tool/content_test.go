package tool_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"numen/internal/core/tool"
)

func TestPreviewContentStaysInBudget(t *testing.T) {
	raw := strings.Repeat("x", 5000)
	preview, external := tool.PreviewContent(raw, 100)
	if !external {
		t.Fatal("oversized content should be externalized")
	}
	if len([]rune(preview)) > 150 {
		t.Fatalf("preview exceeds budget: %d", len([]rune(preview)))
	}
	if !strings.Contains(preview, "externalized") {
		t.Fatal("preview should mention externalization")
	}
}

func TestPreviewContentWithinBudget(t *testing.T) {
	preview, external := tool.PreviewContent("hello", 4000)
	if external || preview != "hello" {
		t.Fatalf("small content should pass through: %q %v", preview, external)
	}
}

func TestSanitizeContentMasksSecrets(t *testing.T) {
	in := "password=\"hunter2\" token: abc"
	out := tool.SanitizeContent(in)
	if strings.Contains(out, "hunter2") {
		t.Fatalf("secret leaked: %q", out)
	}
}

func TestPreviewHandlesMultibyteBoundary(t *testing.T) {
	raw := strings.Repeat("你好", 3000)
	preview, _ := tool.PreviewContent(raw, 100)
	if !utf8.ValidString(preview) {
		t.Fatal("preview is not valid UTF-8")
	}
	if n := len([]rune(preview)); n > 150 {
		t.Fatalf("preview runes exceed budget: %d", n)
	}
}
