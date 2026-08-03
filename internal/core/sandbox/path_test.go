package sandbox_test

import (
	"os"
	"path/filepath"
	"testing"

	"numen/internal/core/sandbox"
)

func TestResolveRejectsEscapes(t *testing.T) {
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs(base)
	cases := []string{"..", "../x", "sub/../../x", abs}
	for _, c := range cases {
		if _, err := sandbox.Resolve(base, c); err == nil {
			t.Fatalf("expected escape rejection for %q", c)
		}
	}
}

func TestResolveAllowsInside(t *testing.T) {
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"a.txt", "sub/b.txt", "."} {
		target, err := sandbox.Resolve(base, p)
		if err != nil {
			t.Fatalf("unexpected error for %q: %v", p, err)
		}
		if !sandbox.Within(base, target) {
			t.Fatalf("%q resolved outside base", p)
		}
	}
}

func TestResolveRejectsSymlinkEscape(t *testing.T) {
	base := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("symlink creation not permitted")
	}
	if _, err := sandbox.Resolve(base, "link.txt"); err == nil {
		t.Fatal("expected symlink escape rejection")
	}
}

func TestResolveRejectsDirectoryLinkEscape(t *testing.T) {
	base := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("directory link (junction on Windows) creation not permitted")
	}
	if _, err := sandbox.Resolve(base, "linked/secret.txt"); err == nil {
		t.Fatal("expected directory link escape rejection")
	}
}

func TestHardlinkInsideBaseStaysWithinSandbox(t *testing.T) {
	base := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link.txt")
	if err := os.Link(outside, link); err != nil {
		t.Skip("hardlink creation not permitted")
	}
	target, err := sandbox.Resolve(base, "link.txt")
	if err != nil {
		t.Fatalf("hardlink inside base should resolve: %v", err)
	}
	if !sandbox.Within(base, target) {
		t.Fatal("hardlink target should remain within base")
	}
}
