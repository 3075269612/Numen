package review

import (
	"testing"

	memfile "numen/internal/adapter/memory/file"
	storemem "numen/internal/adapter/store/memory"
	"numen/internal/core/memory"
	"numen/internal/core/run"
	"numen/internal/core/skill"
)

func TestApplyWritesMemoryAndDraftSkill(t *testing.T) {
	mem, _ := memfile.New(t.TempDir())
	skills := &fakeSkillStore{}
	a := New(mem, skills)
	review := skill.ExperienceReview{
		SourceTraceID: "trace_1",
		MemoryWrites: []memory.MemoryWriteRequest{{
			UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent,
			Content: "fact", SourceTraceID: "trace_1",
		}},
		SkillWrites: []skill.SkillWritePlan{{SkillID: "draft-skill", Name: "Draft", Description: "desc", Body: "body", SourceTraceID: "trace_1"}},
	}
	res, err := a.Apply(review)
	if err != nil {
		t.Fatal(err)
	}
	if res.MemoriesWritten != 1 || res.SkillsWritten != 1 {
		t.Fatalf("apply incomplete: %+v", res)
	}
	if skills.draftStatus != skill.SkillDraft {
		t.Fatalf("skill should be draft: %s", skills.draftStatus)
	}
}

func TestApplyRejectsMissingSource(t *testing.T) {
	mem, _ := memfile.New(t.TempDir())
	a := New(mem, &fakeSkillStore{})
	review := skill.ExperienceReview{
		MemoryWrites: []memory.MemoryWriteRequest{{
			UserID: "u1", RoleID: "r1", Category: memory.CategoryEvent, Content: "x",
		}},
	}
	if _, err := a.Apply(review); err == nil {
		t.Fatal("missing source should be rejected")
	}
}

func TestApplySkipsUntrustedSkillSource(t *testing.T) {
	mem, _ := memfile.New(t.TempDir())
	skills := &fakeSkillStore{}
	a := New(mem, skills)
	a.SkillPolicy = skill.NewDefaultSkillWritePolicy()
	a.Source = "tool"
	review := skill.ExperienceReview{
		SourceTraceID: "trace_1",
		SkillWrites: []skill.SkillWritePlan{{
			SkillID: "draft-skill", Name: "Draft", Description: "desc", Body: "body", SourceTraceID: "trace_1",
		}},
	}
	res, err := a.Apply(review)
	if err != nil {
		t.Fatal(err)
	}
	if res.SkillsWritten != 0 {
		t.Fatalf("untrusted skill write landed: %+v", res)
	}
}

func TestApplySkipsPrivacyViolatingSkill(t *testing.T) {
	mem, _ := memfile.New(t.TempDir())
	skills := &fakeSkillStore{}
	a := New(mem, skills)
	a.SkillPolicy = skill.NewDefaultSkillWritePolicy()
	a.Source = skill.TrustedExperienceApplier
	review := skill.ExperienceReview{
		SourceTraceID: "trace_1",
		SkillWrites: []skill.SkillWritePlan{{
			SkillID: "draft-skill", Name: "Draft", Description: "desc",
			Body: "use userId when calling", SourceTraceID: "trace_1",
		}},
	}
	res, err := a.Apply(review)
	if err != nil {
		t.Fatal(err)
	}
	if res.SkillsWritten != 0 {
		t.Fatalf("privacy-violating skill landed: %+v", res)
	}
}

type fakeSkillStore struct {
	draftStatus skill.SkillStatus
	draftSource string
}

func (f *fakeSkillStore) Index() ([]skill.SkillIndexEntry, error) { return nil, nil }
func (f *fakeSkillStore) Load(id string) (skill.SkillDocument, error) {
	return skill.SkillDocument{}, nil
}
func (f *fakeSkillStore) CreateDraft(doc skill.SkillDocument) error {
	f.draftStatus = doc.Status
	f.draftSource = doc.SourceTraceID
	return nil
}
func (f *fakeSkillStore) Enable(id, trace string) error                     { return nil }
func (f *fakeSkillStore) Disable(id, trace string) error                    { return nil }
func (f *fakeSkillStore) Patch(doc skill.SkillDocument, trace string) error { return nil }
func (f *fakeSkillStore) Archive(id, trace string) error                    { return nil }
func (f *fakeSkillStore) Pin(id, trace string) error                        { return nil }
func (f *fakeSkillStore) Unpin(id, trace string) error                      { return nil }
func (f *fakeSkillStore) Stats(id string) (skill.SkillStats, error) {
	return skill.SkillStats{}, nil
}
func (f *fakeSkillStore) RecordUse(id string, source skill.SkillSource) error { return nil }
func (f *fakeSkillStore) Similar(threshold float64) ([]skill.SkillSimilaritySuggestion, error) {
	return nil, nil
}

func TestApplierDraftSourceIsExperienceTrace(t *testing.T) {
	mem, _ := memfile.New(t.TempDir())
	skills := &fakeSkillStore{}
	traces := storemem.NewTraceStore()
	a := New(mem, skills)
	a.Traces = traces
	a.SourceValidator = &skill.SourceTraceValidator{Traces: traces}
	_ = traces.Append(run.Trace{
		TraceID: "run-trace", RunID: "r1", SessionID: "s1", UserID: "u1", RoleID: "default",
		Kind: "lifecycle", Action: "run_started",
	})
	review := skill.ExperienceReview{
		ReviewID: "review-1", RunID: "r1", SessionID: "s1", UserID: "u1", RoleID: "default",
		SourceTraceID: "run-trace",
		SkillWrites: []skill.SkillWritePlan{{
			SkillID: "draft", Name: "Draft", Body: "# Draft", SourceTraceID: "run-trace",
		}},
	}
	res, err := a.Apply(review)
	if err != nil {
		t.Fatal(err)
	}
	if res.SkillsWritten != 1 {
		t.Fatalf("draft not written: %+v", res)
	}
	if skills.draftSource == "" {
		t.Fatal("draft source not recorded")
	}
	tr, err := traces.Get(skills.draftSource)
	if err != nil {
		t.Fatalf("draft source trace missing: %v", err)
	}
	if tr.Kind != "experience" || tr.Action != "skill_draft_applied" {
		t.Fatalf("draft source must be ExperienceApplier trace: %+v", tr)
	}
}
