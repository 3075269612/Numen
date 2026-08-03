package memory

import (
	"testing"
	"time"

	corectx "numen/internal/core/context"
)

func TestAppendUpdatesLastMessageAtMemory(t *testing.T) {
	s := New()
	before := time.Now().Add(-time.Hour)
	if err := s.Create(corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: before, LastMessageAt: before}); err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	if err := s.AppendMessage("s1", corectx.Message{ID: "m1", Role: corectx.RoleUser, Content: "hi", CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("s1")
	if err != nil {
		t.Fatal(err)
	}
	if got.LastMessageAt.Before(at) {
		t.Fatalf("lastMessageAt not updated: %v", got.LastMessageAt)
	}
}

func TestListByUserMemory(t *testing.T) {
	s := New()
	now := time.Now()
	for _, id := range []string{"s1", "s2", "s3"} {
		user := "u1"
		if id == "s3" {
			user = "u2"
		}
		if err := s.Create(corectx.Session{SessionID: id, UserID: user, CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.ListByUser("u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 sessions for u1, got %d", len(list))
	}
}
