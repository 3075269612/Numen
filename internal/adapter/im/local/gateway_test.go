package local

import (
	"testing"
	"time"

	coreim "numen/internal/core/im"
)

func TestGatewayBindingLifecycle(t *testing.T) {
	st := New("")
	gw := &Gateway{Bindings: st, Messages: st, Now: time.Now}
	b, err := gw.StartBinding("im-alice", "alice")
	if err != nil {
		t.Fatal(err)
	}
	got, err := gw.ConfirmBinding("im-alice", b.Code)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Active {
		t.Fatal("binding not active after confirm")
	}
	if _, err := gw.StartBinding("im-alice", "alice"); err == nil {
		t.Fatal("duplicate active binding accepted")
	}
}

func TestGatewayExpiredBinding(t *testing.T) {
	st := New("")
	now := time.Now()
	gw := &Gateway{Bindings: st, Messages: st, Now: func() time.Time { return now }}
	b, _ := gw.StartBinding("im-bob", "bob")
	gw.Now = func() time.Time { return now.Add(6 * time.Minute) }
	if _, err := gw.ConfirmBinding("im-bob", b.Code); err == nil {
		t.Fatal("expired binding accepted")
	}
}

func TestGatewayUnboundRejectedByStore(t *testing.T) {
	st := New("")
	if _, err := st.GetByAccount("missing"); err == nil {
		t.Fatal("missing binding should not be found")
	}
	_ = coreim.StatusConfirmed
}
