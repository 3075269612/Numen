package memory_test

import (
	"context"
	"path/filepath"
	"testing"

	memtool "numen/internal/adapter/tool/memory"
	"numen/internal/core/run"
)

func ctx(userID, sessionID string) context.Context {
	return run.WithRunContext(context.Background(), run.RunContext{
		RunID:     "r1",
		SessionID: sessionID,
		UserID:    userID,
	})
}

func TestMemoryWriteAndRecallAreUserScoped(t *testing.T) {
	store := memtool.NewStore(filepath.Join(t.TempDir(), "memory.json"))
	writer := &memtool.MemoryWriteToolHandler{Store: store}
	recaller := &memtool.MemoryRecallToolHandler{Store: store}

	if res := writer.Run(ctx("u1", "s1"), map[string]any{"key": "lang", "value": "go"}); res.Kind != "success" {
		t.Fatalf("memory write failed: %+v", res)
	}
	res := recaller.Run(ctx("u1", "s1"), map[string]any{})
	if res.Kind != "success" {
		t.Fatalf("memory recall failed: %+v", res)
	}
	data := res.Data.(map[string]any)
	memory := data["userMemory"].(map[string]string)
	if memory["lang"] != "go" {
		t.Fatalf("user memory missing: %+v", data)
	}
	res2 := recaller.Run(ctx("u2", "s1"), map[string]any{})
	if res2.Kind != "success" {
		t.Fatalf("memory recall u2 failed: %+v", res2)
	}
	if len(res2.Data.(map[string]any)["userMemory"].(map[string]string)) != 0 {
		t.Fatal("user memory leaked across users")
	}
}
