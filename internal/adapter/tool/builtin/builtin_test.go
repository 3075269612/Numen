package builtin_test

import (
	"context"
	"path/filepath"
	"testing"

	"numen/internal/adapter/tool/builtin"
	memtool "numen/internal/adapter/tool/memory"
	"numen/internal/core/run"
)

func TestNoteAndTodoWriteSessionScopedData(t *testing.T) {
	store := memtool.NewStore(filepath.Join(t.TempDir(), "memory.json"))
	note := &builtin.NoteToolHandler{Store: store}
	todo := &builtin.TodoToolHandler{Store: store}
	ctx := run.WithRunContext(context.Background(), run.RunContext{RunID: "r1", SessionID: "s1", UserID: "u1"})

	if res := note.Run(ctx, map[string]any{"content": "remember this"}); res.Kind != "success" {
		t.Fatalf("note failed: %+v", res)
	}
	if res := todo.Run(ctx, map[string]any{"task": "finish task"}); res.Kind != "success" {
		t.Fatalf("todo failed: %+v", res)
	}
	notes, todos, _, err := store.Recall("u1", "s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0] != "remember this" {
		t.Fatalf("notes mismatch: %+v", notes)
	}
	if len(todos) != 1 || todos[0] != "finish task" {
		t.Fatalf("todos mismatch: %+v", todos)
	}
	notes, _, _, _ = store.Recall("u1", "s2")
	if len(notes) != 0 {
		t.Fatal("notes leaked across sessions")
	}
}
