package file_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"numen/internal/adapter/store/memory"
	filetool "numen/internal/adapter/tool/file"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

func newHandlers(t *testing.T) (sandbox.Policy, *filetool.FileReadToolHandler, *filetool.FileWriteToolHandler, *filetool.DocumentWriteToolHandler) {
	t.Helper()
	base := t.TempDir()
	policy := sandbox.DefaultPolicy(base)
	m := memory.New()
	return policy,
		&filetool.FileReadToolHandler{Policy: policy, Traces: m.Traces},
		&filetool.FileWriteToolHandler{Policy: policy, Traces: m.Traces},
		&filetool.DocumentWriteToolHandler{Policy: policy, Traces: m.Traces}
}

func runCtx() context.Context {
	return run.WithRunContext(context.Background(), run.RunContext{RunID: "r1", SessionID: "s1", UserID: "u1"})
}

func TestReadInsideSandbox(t *testing.T) {
	policy, reader, _, _ := newHandlers(t)
	path := filepath.Join(policy.BaseDir, "a.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := reader.Run(runCtx(), map[string]any{"path": "a.txt"})
	if res.Kind != "success" || res.Data.(map[string]any)["content"] != "hello" {
		t.Fatalf("unexpected read result: %+v", res)
	}
}

func TestReadRejectsEscapeAndKeepsOutsideIntact(t *testing.T) {
	_, reader, _, _ := newHandlers(t)
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outside, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := reader.Run(runCtx(), map[string]any{"path": filepath.Join("..", "..", "secret.txt")})
	if res.ErrorKind != tool.KindDenied {
		t.Fatalf("expected denied, got %+v", res)
	}
	data, _ := os.ReadFile(outside)
	if string(data) != "original" {
		t.Fatal("outside file changed")
	}
}

func TestWriteFormatAndSizeLimits(t *testing.T) {
	_, _, writer, _ := newHandlers(t)
	writer.Policy.MaxWriteBytes = 32
	if res := writer.Run(runCtx(), map[string]any{"path": "a.exe", "content": "x"}); res.ErrorKind != tool.KindInvalid || res.Code != "FORMAT_DENIED" {
		t.Fatalf("exe should be format denied: %+v", res)
	}
	if res := writer.Run(runCtx(), map[string]any{"path": "a.txt", "content": "012345678901234567890123456789012"}); res.ErrorKind != tool.KindInvalid || res.Code != "SIZE_LIMIT" {
		t.Fatalf("oversize should be rejected: %+v", res)
	}
}

func TestReadRejectsNonUTF8(t *testing.T) {
	policy, reader, _, _ := newHandlers(t)
	if err := os.WriteFile(filepath.Join(policy.BaseDir, "bad.bin"), []byte{0xff, 0xfe, 0x41}, 0o644); err != nil {
		t.Fatal(err)
	}
	res := reader.Run(runCtx(), map[string]any{"path": "bad.bin"})
	if res.ErrorKind != tool.KindInvalid || res.Code != "ENCODING_UNSUPPORTED" {
		t.Fatalf("expected ENCODING_UNSUPPORTED, got %+v", res)
	}
}

func TestWriteRejectsNonUTF8(t *testing.T) {
	_, _, writer, _ := newHandlers(t)
	res := writer.Run(runCtx(), map[string]any{
		"path":    "bad.txt",
		"content": string([]byte{0xff, 0xfe, 0x41}),
	})
	if res.ErrorKind != tool.KindInvalid || res.Code != "ENCODING_UNSUPPORTED" {
		t.Fatalf("expected ENCODING_UNSUPPORTED, got %+v", res)
	}
	if _, err := os.Stat(filepath.Join(writer.Policy.BaseDir, "bad.txt")); !os.IsNotExist(err) {
		t.Fatal("invalid write should not create a file")
	}
}

func TestWriteInsideSandbox(t *testing.T) {
	policy, _, writer, _ := newHandlers(t)
	res := writer.Run(runCtx(), map[string]any{"path": "out.md", "content": "# hello"})
	if res.Kind != "success" {
		t.Fatalf("write failed: %+v", res)
	}
	data, err := os.ReadFile(filepath.Join(policy.BaseDir, "out.md"))
	if err != nil || string(data) != "# hello" {
		t.Fatalf("file not written correctly: %v %q", err, data)
	}
}

func TestWriteRejectsSymlinkEscape(t *testing.T) {
	policy, _, writer, _ := newHandlers(t)
	outside := filepath.Join(t.TempDir(), "target.txt")
	if err := os.WriteFile(outside, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(policy.BaseDir, "link.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("symlink creation not permitted")
	}
	res := writer.Run(runCtx(), map[string]any{"path": "link.txt", "content": "evil"})
	if res.ErrorKind != tool.KindDenied {
		t.Fatalf("expected denied, got %+v", res)
	}
	data, _ := os.ReadFile(outside)
	if string(data) != "original" {
		t.Fatal("outside file changed through symlink")
	}
}

func TestWriteRejectsDirectoryLinkEscape(t *testing.T) {
	policy, _, writer, _ := newHandlers(t)
	outsideDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(outsideDir, "target.txt"), []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(policy.BaseDir, "linked")
	if err := os.Symlink(outsideDir, link); err != nil {
		t.Skip("directory link (junction on Windows) creation not permitted")
	}
	res := writer.Run(runCtx(), map[string]any{"path": "linked/target.txt", "content": "evil"})
	if res.ErrorKind != tool.KindDenied {
		t.Fatalf("expected denied, got %+v", res)
	}
	data, _ := os.ReadFile(filepath.Join(outsideDir, "target.txt"))
	if string(data) != "original" {
		t.Fatal("outside file changed through directory link")
	}
}

func TestDocumentWriteInsideAllowlist(t *testing.T) {
	_, _, _, doc := newHandlers(t)
	res := doc.Run(runCtx(), map[string]any{"path": "report.md", "content": "report"})
	if res.Kind != "success" {
		t.Fatalf("document write failed: %+v", res)
	}
	res = doc.Run(runCtx(), map[string]any{"path": "report.docx", "content": "# Title\n\nbody"})
	if res.Kind != "success" || res.Data.(map[string]any)["format"] != "docx" {
		t.Fatalf("docx should be written: %+v", res)
	}
}
