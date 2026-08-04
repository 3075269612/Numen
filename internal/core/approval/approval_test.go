package approval

import "testing"

func TestCanDecide(t *testing.T) {
	r := Request{GateEnabled: true, Approvers: []string{"admin"}}
	if !r.CanDecide("admin") {
		t.Fatal("configured approver rejected")
	}
	if r.CanDecide("alice") {
		t.Fatal("non-approver accepted")
	}
	if r.CanDecide("admin") == false {
		t.Fatal("admin should be allowed")
	}
}
