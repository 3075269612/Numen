package sandbox_test

import (
	"testing"

	"numen/internal/core/sandbox"
)

func TestSizeLimitsBoundary(t *testing.T) {
	p := sandbox.DefaultPolicy(t.TempDir())
	p.MaxWriteBytes = 1024
	if err := p.CheckWriteSize(1024); err != nil {
		t.Fatalf("exactly at limit should pass: %v", err)
	}
	if err := p.CheckWriteSize(1025); err == nil {
		t.Fatal("over limit should fail")
	}
	p.MaxReadBytes = 512
	if err := p.CheckReadSize(512); err != nil {
		t.Fatalf("read boundary should pass: %v", err)
	}
	if err := p.CheckReadSize(513); err == nil {
		t.Fatal("read over limit should fail")
	}
}

func TestFormatAndEncodingAllowlist(t *testing.T) {
	p := sandbox.DefaultPolicy(t.TempDir())
	for _, ok := range []string{"a.txt", "b.md", "c.csv", "d.json", "e"} {
		if !p.AllowsFormat(ok) {
			t.Fatalf("%q should be allowed", ok)
		}
	}
	if p.AllowsFormat("a.exe") {
		t.Fatal("exe should be rejected")
	}
	for _, e := range []string{"UTF-8", "utf-8"} {
		if !p.AllowsEncoding(e) {
			t.Fatalf("%q should be allowed", e)
		}
	}
	if p.AllowsEncoding("GBK") {
		t.Fatal("GBK should be rejected by default")
	}
}

func TestDocumentAndAttachmentAllowlists(t *testing.T) {
	p := sandbox.DefaultPolicy(t.TempDir())
	for _, f := range []string{"a.txt", "b.docx", "c.xlsx"} {
		if !p.AllowsDocumentFormat(f) {
			t.Fatalf("%q should be a document format", f)
		}
	}
	if p.AllowsDocumentFormat("a.pdf") {
		t.Fatal("pdf should be rejected")
	}
	for _, m := range []string{"image/png", "image/jpeg", "image/webp", "image/gif"} {
		if !p.AllowsAttachmentMime(m) {
			t.Fatalf("%q should be allowed", m)
		}
	}
	if p.AllowsAttachmentMime("application/pdf") {
		t.Fatal("pdf mime should be rejected")
	}
	p.MaxAttachmentBytes = 8
	if err := p.CheckAttachmentSize(8); err != nil {
		t.Fatalf("attachment boundary should pass: %v", err)
	}
	if err := p.CheckAttachmentSize(9); err == nil {
		t.Fatal("attachment over limit should fail")
	}
}
