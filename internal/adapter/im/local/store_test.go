package local

import (
	"testing"
	"time"

	coreim "numen/internal/core/im"
)

func TestStoreBindingLifecycle(t *testing.T) {
	s := New("")
	b := coreim.Binding{
		AccountID: "im-alice",
		Code:      "code1",
		ExpiresAt: time.Now().Add(time.Minute),
		Status:    coreim.StatusPending,
	}
	if err := s.Create(b); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetByCode("code1"); err != nil || got.AccountID != "im-alice" {
		t.Fatalf("get by code failed: %v %v", got, err)
	}
	b.Status = coreim.StatusConfirmed
	b.Active = true
	if err := s.Update(b); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetByAccount("im-alice")
	if !got.Active {
		t.Fatal("binding not updated")
	}
}

func TestStoreMessages(t *testing.T) {
	s := New("")
	_ = s.Append(coreim.Message{AccountID: "im-a", Direction: coreim.DirectionInbound, Content: "hi", Status: "sent"})
	_ = s.Append(coreim.Message{AccountID: "im-a", Direction: coreim.DirectionOutbound, Content: "hello", Status: "sent"})
	msgs, err := s.ListByAccount("im-a", 10)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("messages = %d err=%v", len(msgs), err)
	}
}
