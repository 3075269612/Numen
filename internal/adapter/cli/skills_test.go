package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	sessionmemory "numen/internal/adapter/session/memory"
	"numen/internal/adapter/store/memory"
	skillstool "numen/internal/adapter/tool/skills"
	corectx "numen/internal/core/context"
	"numen/internal/core/run"
	coreskill "numen/internal/core/skill"
)

func newSkillCLIApp(t *testing.T) (*App, *skillstool.Manager) {
	t.Helper()
	root := t.TempDir()
	skillsRoot := filepath.Join(root, "skills")
	if err := os.MkdirAll(filepath.Join(skillsRoot, "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillsRoot, "alpha", "SKILL.md"), []byte("---\nname: Alpha\ndescription: do alpha\n---\n# Alpha\nbody"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := memory.New()
	mgr := &skillstool.Manager{
		Root:         skillsRoot,
		RegistryPath: filepath.Join(root, "skills-registry.json"),
		Traces:       st.Traces,
		Now:          func() time.Time { return time.Now() },
	}
	if err := mgr.CreateDraft(coreskill.SkillDocument{
		SkillID: "alpha", Body: "---\nname: Alpha\ndescription: do alpha\n---\n# Alpha\nbody",
		SourceTraceID: "draft-trace",
	}); err != nil {
		t.Fatal(err)
	}
	_ = st.Traces.Append(run.Trace{
		TraceID: "draft-trace", RunID: "r1", SessionID: "s1", UserID: "u1", RoleID: "default",
		Kind: "experience", Action: "skill_draft_applied", Timestamp: time.Now(),
	})
	sessions := sessionmemory.New()
	_ = sessions.Create(corectx.Session{SessionID: "s1", UserID: "u1", CreatedAt: time.Now()})
	return &App{Skills: mgr, Traces: st.Traces, Sessions: sessions}, mgr
}

func TestSkillLifecycleAuthorizedAndDenied(t *testing.T) {
	app, mgr := newSkillCLIApp(t)
	app.SkillView("alpha")
	stats, _ := mgr.Stats("alpha")
	if stats.UseCount != 1 {
		t.Fatalf("expected useCount 1, got %+v", stats)
	}

	app.SkillEnable("alpha", "draft-trace", "u1", "s1", "default")
	doc, _ := mgr.Load("alpha")
	if doc.Status != coreskill.SkillActive {
		t.Fatalf("expected active, got %+v", doc)
	}

	app.SkillPatch("alpha", "bad-trace", "u1", "s1", "default", "# hacked")
	doc, _ = mgr.Load("alpha")
	if doc.Body == "# hacked" {
		t.Fatal("unauthorized patch changed body")
	}

	app.SkillPatch("alpha", "draft-trace", "u1", "s1", "default", "# Alpha v2\nupdated")
	doc, _ = mgr.Load("alpha")
	if doc.Body != "# Alpha v2\nupdated" {
		t.Fatalf("authorized patch did not update body: %q", doc.Body)
	}

	app.SkillPin("alpha", "bad-trace", "u1", "s1", "default")
	app.SkillPin("alpha", "draft-trace", "u1", "s1", "default")
	stats, _ = mgr.Stats("alpha")
	if !stats.Pinned || stats.PatchCount != 1 || stats.PinCount != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	app.SkillSimilar(0.75)
	doc, _ = mgr.Load("alpha")
	if doc.Status != coreskill.SkillActive {
		t.Fatalf("similar query should not mutate: %+v", doc)
	}

	app.SkillArchive("alpha", "draft-trace", "u1", "s1", "default")
	doc, _ = mgr.Load("alpha")
	if doc.Status != coreskill.SkillArchived {
		t.Fatalf("expected archived, got %+v", doc)
	}
}
