package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func newSkillTestServer(t *testing.T) (*httptest.Server, *skillstool.Manager) {
	t.Helper()
	root := t.TempDir()
	skillsRoot := filepath.Join(root, "skills")
	if err := os.MkdirAll(filepath.Join(skillsRoot, "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(skillsRoot, "beta"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillsRoot, "alpha", "SKILL.md"), []byte("---\nname: Alpha\ndescription: do alpha\n---\n# Alpha\nbody"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillsRoot, "beta", "SKILL.md"), []byte("---\nname: Beta\ndescription: do beta\n---\n# Beta\nbody"), 0o644); err != nil {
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
	if err := mgr.CreateDraft(coreskill.SkillDocument{
		SkillID: "beta", Body: "---\nname: Beta\ndescription: do beta\n---\n# Beta\nbody",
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
	srv := New("", &App{Skills: mgr, Traces: st.Traces, Sessions: sessions, Mode: "memory"})
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)
	return ts, mgr
}

func TestSkillLifecycleStatsAndSimilarHTTP(t *testing.T) {
	ts, mgr := newSkillTestServer(t)
	base := ts.URL + "/v1/skills"
	idQuery := "userId=u1&sessionId=s1&roleId=default"

	resp, err := http.Get(base + "/alpha")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("view failed: %d", resp.StatusCode)
	}
	resp.Body.Close()

	stats := getSkillStats(t, ts, "alpha")
	if stats.UseCount != 1 {
		t.Fatalf("expected useCount 1, got %+v", stats)
	}

	resp, err = http.Get(base + "/similar?threshold=0.75")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("similar failed: %d", resp.StatusCode)
	}
	resp.Body.Close()
	doc, _ := mgr.Load("alpha")
	if doc.Status != coreskill.SkillDraft {
		t.Fatalf("similar query should not mutate skill: %+v", doc)
	}

	resp, err = http.Post(base+"/alpha/enable?"+idQuery+"&sourceTraceId=draft-trace", "application/json", bytes.NewReader(nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("enable failed: %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp, err = http.Post(base+"/alpha/patch?"+idQuery+"&sourceTraceId=bad-trace", "application/json", bytes.NewReader([]byte(`{"body":"# hacked"}`)))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("unauthorized patch should be forbidden: %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp, err = http.Post(base+"/alpha/patch?"+idQuery+"&sourceTraceId=draft-trace", "application/json", bytes.NewReader([]byte(`{"body":"# Alpha v2\nupdated"}`)))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch failed: %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp, err = http.Post(base+"/alpha/pin?"+idQuery+"&sourceTraceId=bad-trace", "application/json", bytes.NewReader(nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("unauthorized pin should be forbidden: %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp, err = http.Post(base+"/alpha/pin?"+idQuery+"&sourceTraceId=draft-trace", "application/json", bytes.NewReader(nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pin failed: %d", resp.StatusCode)
	}
	resp.Body.Close()

	stats = getSkillStats(t, ts, "alpha")
	if !stats.Pinned || stats.PatchCount != 1 || stats.PinCount != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	resp, err = http.Post(base+"/alpha/archive?"+idQuery+"&sourceTraceId=draft-trace", "application/json", bytes.NewReader(nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive failed: %d", resp.StatusCode)
	}
	resp.Body.Close()
	doc, _ = mgr.Load("alpha")
	if doc.Status != coreskill.SkillArchived {
		t.Fatalf("skill should be archived: %+v", doc)
	}
}

func getSkillStats(t *testing.T, ts *httptest.Server, skillID string) coreskill.SkillStats {
	t.Helper()
	resp, err := http.Get(ts.URL + "/v1/skills/" + skillID + "/stats")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		OK   bool                 `json:"ok"`
		Data coreskill.SkillStats `json:"data"`
		Err  *map[string]any      `json:"error,omitempty"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.OK {
		t.Fatalf("stats failed: %d %+v", resp.StatusCode, out.Err)
	}
	return out.Data
}
