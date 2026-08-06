package file_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"numen/internal/adapter/store/memory"
	filetool "numen/internal/adapter/tool/file"
	"numen/internal/core/document"
	"numen/internal/core/run"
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
	if docs[0]["format"] != "md" {
		t.Fatalf("document list missing format: %+v", docs[0])
	}
	res = lister.Run(runCtx(), map[string]any{"path": "sub"})
	docs = res.Data.(map[string]any)["documents"].([]map[string]any)
	if len(docs) != 1 || docs[0]["name"] != "b.json" {
		t.Fatalf("unexpected sub listing: %+v", docs)
	}
}

func TestDocxReadWriteRoundTrip(t *testing.T) {
	policy, reader, _ := newDocumentHandlers(t)
	writer := &filetool.DocumentWriteToolHandler{Policy: policy, Traces: reader.Traces}
	res := writer.Run(runCtx(), map[string]any{"path": "roundtrip.docx", "content": "# Head\n\nbody"})
	if res.Kind != "success" {
		t.Fatalf("docx write failed: %+v", res)
	}
	res = reader.Run(runCtx(), map[string]any{"path": "roundtrip.docx"})
	if res.Kind != "success" {
		t.Fatalf("docx read failed: %+v", res)
	}
	content := res.Data.(map[string]any)["content"].(string)
	if content != "# Head\n\nbody\n" {
		t.Fatalf("unexpected docx content: %q", content)
	}
}

func TestXlsxReadWriteRoundTripPreservesOtherSheets(t *testing.T) {
	policy, reader, _ := newDocumentHandlers(t)
	writer := &filetool.DocumentWriteToolHandler{Policy: policy, Traces: reader.Traces}
	initial := `{"sheets":[{"name":"Sheet1","rows":[["A","B"],["1","2"]]},{"name":"Sheet2","rows":[["keep"]]}]}`
	if res := writer.Run(runCtx(), map[string]any{"path": "book.xlsx", "content": initial}); res.Kind != "success" {
		t.Fatalf("xlsx initial write failed: %+v", res)
	}
	res := reader.Run(runCtx(), map[string]any{"path": "book.xlsx"})
	if res.Kind != "success" {
		t.Fatalf("xlsx read failed: %+v", res)
	}
	var wb document.Workbook
	if err := json.Unmarshal([]byte(res.Data.(map[string]any)["content"].(string)), &wb); err != nil {
		t.Fatal(err)
	}
	if len(wb.Sheets) != 2 || wb.Sheets[1].Rows[0][0] != "keep" {
		t.Fatalf("unexpected workbook: %+v", wb)
	}
	wb.Sheets[0].Rows = [][]string{{"A", "B"}, {"updated", "3"}}
	updated, _ := json.Marshal(wb)
	if res := writer.Run(runCtx(), map[string]any{"path": "book.xlsx", "content": string(updated)}); res.Kind != "success" {
		t.Fatalf("xlsx update write failed: %+v", res)
	}
	res = reader.Run(runCtx(), map[string]any{"path": "book.xlsx"})
	if res.Kind != "success" {
		t.Fatalf("xlsx second read failed: %+v", res)
	}
	_ = json.Unmarshal([]byte(res.Data.(map[string]any)["content"].(string)), &wb)
	if wb.Sheets[0].Rows[1][0] != "updated" {
		t.Fatalf("sheet1 not updated: %+v", wb.Sheets[0].Rows)
	}
	if wb.Sheets[1].Rows[0][0] != "keep" {
		t.Fatalf("sheet2 changed: %+v", wb.Sheets[1].Rows)
	}
}

func TestDocumentParseFailureLeavesFileIntact(t *testing.T) {
	policy, reader, _ := newDocumentHandlers(t)
	if err := os.WriteFile(filepath.Join(policy.BaseDir, "bad.docx"), []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := reader.Run(runCtx(), map[string]any{"path": "bad.docx"})
	if res.Code != "PARSE_FAILED" {
		t.Fatalf("expected PARSE_FAILED, got %+v", res)
	}
	data, _ := os.ReadFile(filepath.Join(policy.BaseDir, "bad.docx"))
	if string(data) != "not a zip" {
		t.Fatal("parse failure must not modify target file")
	}
}

func TestDocumentOperationTraces(t *testing.T) {
	policy, reader, _ := newDocumentHandlers(t)
	writer := &filetool.DocumentWriteToolHandler{Policy: policy, Traces: reader.Traces}
	if res := writer.Run(runCtx(), map[string]any{"path": "traced.docx", "content": "# Traced\n\nbody"}); res.Kind != "success" {
		t.Fatalf("write failed: %+v", res)
	}
	if err := os.WriteFile(filepath.Join(policy.BaseDir, "broken.docx"), []byte("bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := reader.Run(runCtx(), map[string]any{"path": "broken.docx"}); res.Code != "PARSE_FAILED" {
		t.Fatalf("expected parse failure: %+v", res)
	}
	traces, _ := reader.Traces.ListAll()
	var wrote, parsed bool
	for _, tr := range traces {
		if tr.EventType == run.EventDocumentWriteCompleted && tr.Detail["path"] == "traced.docx" {
			wrote = true
		}
		if tr.EventType == run.EventDocumentParseFailed && tr.Detail["path"] == "broken.docx" {
			parsed = true
		}
	}
	if !wrote || !parsed {
		t.Fatalf("document traces missing: %+v", traces)
	}
}
