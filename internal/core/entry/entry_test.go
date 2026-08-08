package entry

import "testing"

func TestNormalizeSource(t *testing.T) {
	if got := NormalizeSource("Browser"); got != SourceBrowser {
		t.Fatalf("normalize browser = %q", got)
	}
	if got := NormalizeSource(""); got != "" {
		t.Fatalf("normalize empty = %q", got)
	}
}

func TestValidateSource(t *testing.T) {
	if err := Validate(SourceIM); err != nil {
		t.Fatalf("valid source rejected: %v", err)
	}
	if err := Validate("web"); err == nil {
		t.Fatal("unknown source accepted")
	}
}
