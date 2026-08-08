package im

import "testing"

func TestQRCodePayload(t *testing.T) {
	if got := NewQRCodePayload("abc"); string(got) != "numen-im://bind/abc" {
		t.Fatalf("unexpected payload %q", got)
	}
}

func TestBindingValidate(t *testing.T) {
	if err := (Binding{AccountID: "im-alice"}).Validate(); err != nil {
		t.Fatalf("valid binding rejected: %v", err)
	}
	if err := (Binding{AccountID: "../im"}).Validate(); err == nil {
		t.Fatal("path-like account accepted")
	}
}
