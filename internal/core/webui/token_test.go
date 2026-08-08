package webui

import "testing"

func TestLocalTokenValidate(t *testing.T) {
	if err := (LocalToken{UserID: "alice", DefaultRoleID: "default"}).Validate(); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if err := (LocalToken{UserID: "../alice"}).Validate(); err == nil {
		t.Fatal("path-like userId accepted")
	}
}
