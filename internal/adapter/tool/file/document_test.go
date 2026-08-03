package file_test

import (
	"os"
	"path/filepath"
	"testing"

	"numen/internal/adapter/store/memory"
	filetool "numen/internal/adapter/tool/file"
	"numen/internal/core/sandbox"
)

func newDocumentHandlers(t *testing.T) (sandbox.Policy, *filetool.DocumentReadToolHandler, *filetool.DocumentListToolHandler) {
	t.Helper()
	base := t.TempDir()
	policy := sandbox.DefaultPolicy(base)
	if err := os.WriteFile(filepath.Join(base, "a.md"), []byte("# doc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "a.exe"), []byte("nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "sub", "b.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := memory.New()
	return policy,
		&filetool.DocumentReadToolHandler{Policy: policy, Traces: m.Traces},
		&filetool.DocumentListToolHandler{Policy: policy, Traces: m.Traces}
}

func TestDocumentReadAllowlistedFormat(t *testing.T) {
	_, reader, _ := newDocumentHandlers(t)
	if res := reader.Run(runCtx(), map[string]any{"path": "a.md"}); res.Kind != "success" {
		t.Fatalf("document read failed: %+v", res)
	}
	if res := reader.Run(runCtx(), map[string]any{"path": "a.exe"}); res.Code != "FORMAT_DENIED" {
		t.Fatalf("exe should be format denied: %+v", res)
	}
}

func TestDocumentListOnlyAllowlisted(t *testing.T) {
	_, _, lister := newDocumentHandlers(t)
	res := lister.Run(runCtx(), map[string]any{})
	if res.Kind != "success" {
		t.Fatalf("document list failed: %+v", res)
	}
	docs := res.Data.(map[string]any)["documents"].([]map[string]any)
	if len(docs) != 1 || docs[0]["name"] != "a.md" {
		t.Fatalf("unexpected document list: %+v", docs)
	}
	res = lister.Run(runCtx(), map[string]any{"path": "sub"})
	docs = res.Data.(map[string]any)["documents"].([]map[string]any)
	if len(docs) != 1 || docs[0]["name"] != "b.json" {
		t.Fatalf("unexpected sub listing: %+v", docs)
	}
}
