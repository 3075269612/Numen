package file

import (
	"path/filepath"
	"testing"
	"time"

	memstore "numen/internal/adapter/session/memory"
	corectx "numen/internal/core/context"
)

func TestMessageJSONRoundTripAndToolLinkage(t *testing.T) {
	s := memstore.New()
	session := corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: time.Now()}
	if err := s.Create(session); err != nil {
		t.Fatal(err)
	}
	assistant := corectx.Message{
		ID: "m1", Role: corectx.RoleAssistant, Content: "call",
		ToolCalls: []corectx.ToolCall{{ID: "call_1", Name: "calculator", Arguments: map[string]any{"expression": "1+2"}}},
		CreatedAt: time.Now(),
	}
	if err := s.AppendMessage("s1", assistant); err != nil {
		t.Fatal(err)
	}
	toolMsg := corectx.Message{ID: "m2", Role: corectx.RoleTool, ToolCallID: "call_1", Content: "3", CreatedAt: time.Now()}
	if err := s.AppendMessage("s1", toolMsg); err != nil {
		t.Fatal(err)
	}
	msgs, err := s.LoadMessages("s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[1].ToolCallID != "call_1" {
		t.Fatalf("tool linkage lost: %+v", msgs)
	}
}

func TestFileModeSessionReloadAcrossStoreRecreation(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "data")
	store1, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	session := corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: time.Now()}
	if err := store1.Create(session); err != nil {
		t.Fatal(err)
	}
	if err := store1.AppendMessage("s1", corectx.Message{ID: "m1", Role: corectx.RoleUser, Content: "hello", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	store2, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := store2.LoadMessages("s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Content != "hello" {
		t.Fatalf("history not restored: %+v", got)
	}
}

func TestAppendUpdatesLastMessageAt(t *testing.T) {
	dir := t.TempDir()
	s, err := New(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now().Add(-time.Hour)
	session := corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: before, LastMessageAt: before}
	if err := s.Create(session); err != nil {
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

func TestListByUserIsolation(t *testing.T) {
	dir := t.TempDir()
	s, err := New(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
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
