package skill

import (
	"errors"
	"testing"

	"numen/internal/core/governance"
	"numen/internal/core/run"
)

func TestDefaultSkillWritePolicyTrustedSource(t *testing.T) {
	p := NewDefaultSkillWritePolicy()
	if !p.CanWrite(TrustedExperienceApplier) {
		t.Fatal("trusted source rejected")
	}
	if p.CanWrite("tool") {
		t.Fatal("untrusted source accepted")
	}
}

func TestDefaultSkillWritePolicyRejectsPrivacy(t *testing.T) {
	p := NewDefaultSkillWritePolicy()
	err := p.ValidatePrivacy(SkillDocument{Name: "s", Body: "use userId when calling"})
	if err == nil {
		t.Fatal("sensitive field accepted")
	}
	if err := p.ValidatePrivacy(SkillDocument{Name: "s", Body: "use role id"}); err != nil {
		t.Fatalf("safe skill rejected: %v", err)
	}
}

type noTraceStore struct{}

func (noTraceStore) Append(run.Trace) error                         { return nil }
func (noTraceStore) ListAll(...run.TraceQuery) ([]run.Trace, error) { return nil, nil }
func (noTraceStore) ListByRun(runID string, q ...run.TraceQuery) ([]run.Trace, error) {
	return nil, nil
}
func (noTraceStore) ListBySession(sessionID string, q ...run.TraceQuery) ([]run.Trace, error) {
	return nil, nil
}
func (noTraceStore) Get(traceID string) (run.Trace, error) {
	return run.Trace{}, errors.New("trace not found")
}

func TestSourceTraceValidatorRejectsMissingTrace(t *testing.T) {
	v := &SourceTraceValidator{Traces: noTraceStore{}}
	err := v.Validate("missing", governance.Identity{UserID: "u1", SessionID: "s1", RoleID: "r1"})
	if err == nil {
		t.Fatal("missing trace accepted")
	}
}

type singleTraceStore struct {
	tr run.Trace
}

func (s *singleTraceStore) Append(run.Trace) error                         { return nil }
func (s *singleTraceStore) ListAll(...run.TraceQuery) ([]run.Trace, error) { return nil, nil }
func (s *singleTraceStore) ListByRun(runID string, q ...run.TraceQuery) ([]run.Trace, error) {
	return nil, nil
}
func (s *singleTraceStore) ListBySession(sessionID string, q ...run.TraceQuery) ([]run.Trace, error) {
	return nil, nil
}
func (s *singleTraceStore) Get(traceID string) (run.Trace, error) { return s.tr, nil }

func TestValidateSkillSourceRequiresExperienceTrace(t *testing.T) {
	id := governance.Identity{UserID: "u1", SessionID: "s1", RoleID: "r1"}
	runTrace := &singleTraceStore{tr: run.Trace{
		TraceID: "t1", RunID: "r1", SessionID: "s1", UserID: "u1", RoleID: "r1",
		Kind: "lifecycle", Action: "run_started",
	}}
	v := &SourceTraceValidator{Traces: runTrace}
	if err := v.ValidateSkillSource("t1", id); err == nil {
		t.Fatal("run trace accepted as skill source")
	}
	expTrace := &singleTraceStore{tr: run.Trace{
		TraceID: "t2", RunID: "r1", SessionID: "s1", UserID: "u1", RoleID: "r1",
		Kind: "experience", Action: "skill_draft_applied",
	}}
	v.Traces = expTrace
	if err := v.ValidateSkillSource("t2", id); err != nil {
		t.Fatalf("experience trace rejected: %v", err)
	}
}
