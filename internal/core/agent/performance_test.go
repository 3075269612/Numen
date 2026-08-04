package agent_test

import (
	"context"
	"testing"
	"time"

	defaultprompt "numen/internal/adapter/prompt/default"
	sessionmem "numen/internal/adapter/session/memory"
	"numen/internal/adapter/sse"
	storemem "numen/internal/adapter/store/memory"
	"numen/internal/core/agent"
	corectx "numen/internal/core/context"
	"numen/internal/core/run"
)

func TestSessionLoadPerformance(t *testing.T) {
	sessions := sessionmem.New()
	if err := sessions.Create(corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1000; i++ {
		_ = sessions.AppendMessage("s1", corectx.Message{
			ID: "m", Role: corectx.RoleUser, Content: "hello", CreatedAt: time.Now(),
		})
	}
	start := time.Now()
	if _, err := sessions.LoadMessages("s1"); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("session load too slow: %s", elapsed)
	}
}

func TestPromptBuildPerformance(t *testing.T) {
	builder := defaultprompt.New()
	history := make([]corectx.Message, 0, 1000)
	for i := 0; i < 1000; i++ {
		history = append(history, corectx.Message{
			ID: "m", Role: corectx.RoleUser, Content: "hello", CreatedAt: time.Now(),
		})
	}
	start := time.Now()
	if _, err := builder.Build(corectx.PromptBuildRequest{Sources: corectx.PromptSources{}, History: history}); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("prompt build too slow: %s", elapsed)
	}
}

func TestSSEEmitterPerformance(t *testing.T) {
	var buf discardWriter
	e := sse.New(&buf)
	start := time.Now()
	for i := 0; i < 100; i++ {
		if err := e.Emit(context.Background(), agent.StreamEvent{Type: agent.EventTrace, Payload: map[string]any{"i": i}}); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("sse emitter too slow: %s", elapsed)
	}
}

func TestTraceAppendAndSessionQueryPerformance(t *testing.T) {
	st := storemem.NewTraceStore()
	start := time.Now()
	for i := 0; i < 1000; i++ {
		if err := st.Append(run.Trace{
			TraceID:   "t" + string(rune('a'+i%26)) + string(rune('0'+i/26)),
			RunID:     "r" + string(rune('0'+i%10)),
			SessionID: "s1",
			Step:      -1,
			EventType: run.EventRunStarted,
			Timestamp: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("trace append too slow: %s", elapsed)
	}
	start = time.Now()
	list, err := st.ListBySession("s1")
	if err != nil || len(list) != 1000 {
		t.Fatalf("session query failed: %v %d", err, len(list))
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("session trace query too slow: %s", elapsed)
	}
}

type discardWriter struct{}

func (discardWriter) Write(p []byte) (int, error) { return len(p), nil }
