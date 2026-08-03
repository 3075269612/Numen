package defaultcompress

import (
	"context"
	"reflect"
	"testing"

	"numen/internal/adapter/model/fake"
	corectx "numen/internal/core/context"
	"numen/internal/core/memory"
)

func TestWatermarkTrigger(t *testing.T) {
	c := New()
	policy := corectx.DefaultCompressionPolicy()
	if c.ShouldCompress(corectx.UsageInfo{InputTokens: 50000}, policy) {
		t.Fatal("below high watermark should not compress")
	}
	if !c.ShouldCompress(corectx.UsageInfo{InputTokens: 100000}, policy) {
		t.Fatal("at high watermark should compress")
	}
}

func TestFirstAndRecentMessagesProtected(t *testing.T) {
	c := New()
	policy := corectx.DefaultCompressionPolicy()
	history := make([]corectx.Message, 0, 14)
	for i := 0; i < 14; i++ {
		history = append(history, corectx.Message{ID: fmtID(i), Role: corectx.RoleUser, Content: "message"})
	}
	cp, err := NewCheckpointStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Compress(context.Background(), history, "s1", "u1", "r1", policy, fake.New(), nil, cp)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compressed {
		t.Fatal("expected compression")
	}
	if len(res.ContextMessages) >= len(history) {
		t.Fatalf("compression did not reduce context: %d", len(res.ContextMessages))
	}
	first := res.ContextMessages[0]
	last := res.ContextMessages[len(res.ContextMessages)-1]
	if first.ID != history[0].ID || last.ID != history[len(history)-1].ID {
		t.Fatalf("protected messages lost: first=%s last=%s", first.ID, last.ID)
	}
}

func TestCompressionFailureIsolation(t *testing.T) {
	c := New()
	client := &fake.Client{ResponseFunc: func(corectx.ChatRequest) (corectx.ChatResponse, error) {
		return corectx.ChatResponse{}, context.DeadlineExceeded
	}}
	history := make([]corectx.Message, 0, 14)
	for i := 0; i < 14; i++ {
		history = append(history, corectx.Message{ID: fmtID(i), Role: corectx.RoleUser, Content: "message"})
	}
	res, err := c.Compress(context.Background(), history, "s1", "u1", "r1", corectx.DefaultCompressionPolicy(), client, nil, nil)
	if err == nil || res.Compressed {
		t.Fatalf("failure should not compress: err=%v res=%+v", err, res)
	}
}

func TestToolRoundNotSplit(t *testing.T) {
	c := New()
	history := []corectx.Message{
		{ID: "a", Role: corectx.RoleUser, Content: "1"},
		{ID: "b", Role: corectx.RoleUser, Content: "2"},
		{ID: "c", Role: corectx.RoleAssistant, Content: "call", ToolCalls: []corectx.ToolCall{{ID: "c1"}}},
		{ID: "d", Role: corectx.RoleTool, ToolCallID: "c1", Content: "3"},
		{ID: "e", Role: corectx.RoleUser, Content: "4"},
		{ID: "f", Role: corectx.RoleUser, Content: "5"},
		{ID: "g", Role: corectx.RoleUser, Content: "6"},
		{ID: "h", Role: corectx.RoleUser, Content: "7"},
		{ID: "i", Role: corectx.RoleUser, Content: "8"},
		{ID: "j", Role: corectx.RoleUser, Content: "9"},
		{ID: "k", Role: corectx.RoleUser, Content: "10"},
		{ID: "l", Role: corectx.RoleUser, Content: "11"},
	}
	cp, _ := NewCheckpointStore(t.TempDir())
	res, err := c.Compress(context.Background(), history, "s1", "u1", "r1", corectx.DefaultCompressionPolicy(), fake.New(), nil, cp)
	if err != nil {
		t.Fatal(err)
	}
	if res.Compressed {
		hasAssistant := false
		hasTool := false
		for _, m := range res.ContextMessages {
			if m.ID == "c" {
				hasAssistant = true
			}
			if m.ID == "d" {
				hasTool = true
			}
		}
		if hasAssistant != hasTool {
			t.Fatalf("tool round split: assistant=%v tool=%v", hasAssistant, hasTool)
		}
	}
}

type fakeWriter struct {
	submitted []memory.MemoryWriteRequest
}

func (w *fakeWriter) Submit(req memory.MemoryWriteRequest) memory.MemoryWriteResult {
	w.submitted = append(w.submitted, req)
	return memory.MemoryWriteResult{MemoryID: req.MemoryID, Success: true}
}

func (w *fakeWriter) SubmitAsync(req memory.MemoryWriteRequest) (<-chan memory.MemoryWriteResult, error) {
	ch := make(chan memory.MemoryWriteResult, 1)
	ch <- w.Submit(req)
	return ch, nil
}

func (w *fakeWriter) Shutdown() {}

func TestAsyncMemoryWriteOnCompression(t *testing.T) {
	c := New()
	writer := &fakeWriter{}
	history := make([]corectx.Message, 0, 14)
	for i := 0; i < 14; i++ {
		history = append(history, corectx.Message{ID: fmtID(i), Role: corectx.RoleUser, Content: "message"})
	}
	cp, _ := NewCheckpointStore(t.TempDir())
	res, err := c.Compress(context.Background(), history, "s1", "u1", "r1", corectx.DefaultCompressionPolicy(), fake.New(), writer, cp)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compressed || len(writer.submitted) == 0 {
		t.Fatalf("memory write missing: res=%+v writes=%d", res, len(writer.submitted))
	}
}

func TestOriginalHistoryUnchanged(t *testing.T) {
	c := New()
	history := make([]corectx.Message, 0, 14)
	for i := 0; i < 14; i++ {
		history = append(history, corectx.Message{ID: fmtID(i), Role: corectx.RoleUser, Content: "message"})
	}
	before := append([]corectx.Message(nil), history...)
	cp, _ := NewCheckpointStore(t.TempDir())
	res, err := c.Compress(context.Background(), history, "s1", "u1", "r1", corectx.DefaultCompressionPolicy(), fake.New(), nil, cp)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compressed {
		t.Fatal("expected compression")
	}
	if !reflect.DeepEqual(history, before) {
		t.Fatal("raw history was mutated by compression")
	}
}

func fmtID(i int) string {
	return "m" + string(rune('0'+i))
}
