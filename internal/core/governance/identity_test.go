package governance

import "testing"

func TestIdentityValidate(t *testing.T) {
	valid := Identity{UserID: "alice", SessionID: "sess_001", RoleID: "assistant"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid identity rejected: %v", err)
	}
	bad := Identity{UserID: "../etc", SessionID: "sess_001", RoleID: "assistant"}
	if err := bad.Validate(); err == nil {
		t.Fatal("path-like userId accepted")
	}
}

func TestOwns(t *testing.T) {
	owner := Identity{UserID: "alice", SessionID: "sess_001", RoleID: "assistant"}
	same := owner
	if err := Owns(owner, same); err != nil {
		t.Fatalf("matching identity rejected: %v", err)
	}
	other := Identity{UserID: "bob", SessionID: "sess_001", RoleID: "assistant"}
	if err := Owns(owner, other); err == nil {
		t.Fatal("cross-user identity accepted")
	}
}
