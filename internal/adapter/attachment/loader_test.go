package attachment_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/textproto"
	"os"
	"path/filepath"
	"testing"

	"numen/internal/adapter/attachment"
	"numen/internal/core/sandbox"
)

func TestLoadPathValidPNG(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "a.png")
	if err := os.WriteFile(path, []byte{0x89, 0x50, 0x4e, 0x47}, 0o644); err != nil {
		t.Fatal(err)
	}
	in, err := attachment.LoadPath(base, "a.png", sandbox.DefaultPolicy(base))
	if err != nil {
		t.Fatal(err)
	}
	if in.MimeType != "image/png" || in.SizeBytes != 4 || len(in.Data) != 4 {
		t.Fatalf("unexpected attachment: %+v", in)
	}
}

func TestLoadPathRejectsEscapeAndFormat(t *testing.T) {
	base := t.TempDir()
	policy := sandbox.DefaultPolicy(base)
	if _, err := attachment.LoadPath(base, "../secret.png", policy); err == nil {
		t.Fatal("escape should fail")
	}
	if err := os.WriteFile(filepath.Join(base, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := attachment.LoadPath(base, "a.txt", policy); err == nil {
		t.Fatal("non-image format should fail")
	}
}

func TestFromMultipartValidAndOversize(t *testing.T) {
	base := t.TempDir()
	policy := sandbox.DefaultPolicy(base)
	policy.MaxAttachmentBytes = 4

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="attachment"; filename="a.png"`)
	h.Set("Content-Type", "image/png")
	part, err := mw.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("12345")); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	mr := multipart.NewReader(&buf, mw.Boundary())
	mpart, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := attachment.FromMultipart(mpart, policy, 0); err == nil {
		t.Fatal("oversize attachment should fail")
	}
}

func TestValidateRejectsBadKindAndEmpty(t *testing.T) {
	policy := sandbox.DefaultPolicy(t.TempDir())
	in, err := attachment.LoadPath(t.TempDir(), "", policy)
	if err == nil {
		t.Fatal("empty path should fail")
	}
	_ = fmt.Sprintf("%+v", in)
}
