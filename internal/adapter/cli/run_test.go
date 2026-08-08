package cli

import (
	"context"
	"testing"
	"time"

	sessionmemory "numen/internal/adapter/session/memory"
	corectx "numen/internal/core/context"
	"numen/internal/core/entry"
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

type fakeRunService struct {
	started bool
}

func (f *fakeRunService) Start(_ context.Context, session run.SessionID, user run.UserID, runTimeout, toolTimeout time.Duration, calls []tool.Call) (run.Run, error) {
	return f.StartWithIdentity(context.Background(), session, user, "default", runTimeout, toolTimeout, nil, calls)
}

func (f *fakeRunService) StartWithEnablement(_ context.Context, session run.SessionID, user run.UserID, runTimeout, toolTimeout time.Duration, enabledTools []string, calls []tool.Call) (run.Run, error) {
	return f.StartWithIdentity(context.Background(), session, user, "default", runTimeout, toolTimeout, enabledTools, calls)
}

func (f *fakeRunService) StartWithIdentity(_ context.Context, session run.SessionID, user run.UserID, role string, _ time.Duration, _ time.Duration, _ []string, _ []tool.Call) (run.Run, error) {
	f.started = true
	return run.Run{RunID: "run_1", SessionID: session, UserID: user, RoleID: role}, nil
}

func (f *fakeRunService) StartWithIdentityEntry(_ context.Context, session run.SessionID, user run.UserID, role string, _ time.Duration, _ time.Duration, _ []string, _ []tool.Call, _ entry.Source) (run.Run, error) {
	f.started = true
	return run.Run{RunID: "run_1", SessionID: session, UserID: user, RoleID: role}, nil
}

func (f *fakeRunService) Status(_ run.ID) (run.Run, error) {
	return run.Run{}, nil
}

func (f *fakeRunService) Cancel(_ run.ID) (run.Run, error) {
	return run.Run{}, nil
}

func (f *fakeRunService) List() ([]run.Run, error) {
	return nil, nil
}

func TestStartWithToolsAndRoleReusesOwnedSession(t *testing.T) {
	sessions := sessionmemory.New()
	if err := sessions.Create(corectx.Session{SessionID: "s1", UserID: "alice", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	fake := &fakeRunService{}
	app := &App{Sessions: sessions, Runs: fake}
	runID := app.StartWithToolsAndRole(context.Background(), "s1", "alice", "assistant", 0, 0, nil, nil)
	if runID == "" || !fake.started {
		t.Fatalf("owned session was not reused: runID=%q started=%v", runID, fake.started)
	}
}

func TestStartWithToolsAndRoleRejectsCrossUserSession(t *testing.T) {
	sessions := sessionmemory.New()
	if err := sessions.Create(corectx.Session{SessionID: "s1", UserID: "alice", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	fake := &fakeRunService{}
	app := &App{Sessions: sessions, Runs: fake}
	runID := app.StartWithToolsAndRole(context.Background(), "s1", "bob", "assistant", 0, 0, nil, nil)
	if runID != "" || fake.started {
		t.Fatalf("cross-user session was accepted: runID=%q started=%v", runID, fake.started)
	}
}

func TestStartWithToolsAndRoleCreatesMissingSession(t *testing.T) {
	sessions := sessionmemory.New()
	fake := &fakeRunService{}
	app := &App{Sessions: sessions, Runs: fake}
	runID := app.StartWithToolsAndRole(context.Background(), "s1", "alice", "assistant", 0, 0, nil, nil)
	if runID == "" || !fake.started {
		t.Fatalf("missing session was not created and started: runID=%q started=%v", runID, fake.started)
	}
	cur, err := sessions.Get("s1")
	if err != nil || cur.UserID != "alice" {
		t.Fatalf("session not created for owner: session=%+v err=%v", cur, err)
	}
}
