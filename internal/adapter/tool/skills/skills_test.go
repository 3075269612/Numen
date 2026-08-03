package skills_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	skillstool "numen/internal/adapter/tool/skills"
)

func newManager(t *testing.T) (*skillstool.Manager, string, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "skills")
	if err := os.MkdirAll(filepath.Join(root, "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "beta"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "SKILL.md"), []byte("# alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "beta", "SKILL.md"), []byte("# beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &skillstool.Manager{Root: root, RegistryPath: filepath.Join(t.TempDir(), "skills-registry.json")}, root, "alpha"
}

func TestSkillsListViewEnableDisable(t *testing.T) {
	mgr, _, alpha := newManager(t)
	list := &skillstool.SkillsListToolHandler{Manager: mgr}
	view := &skillstool.SkillViewToolHandler{Manager: mgr}
	manage := &skillstool.SkillManageToolHandler{Manager: mgr}

	res := list.Run(context.Background(), map[string]any{})
	if res.Kind != "success" || len(res.Data.(map[string]any)["skills"].([]map[string]any)) != 2 {
		t.Fatalf("skills list failed: %+v", res)
	}
	if res := view.Run(context.Background(), map[string]any{"name": alpha}); res.Kind != "success" {
		t.Fatalf("skills view failed: %+v", res)
	}
	if res := manage.Run(context.Background(), map[string]any{"op": "enable", "name": alpha}); res.Kind != "success" {
		t.Fatalf("enable failed: %+v", res)
	}
	b, err := os.ReadFile(mgr.RegistryPath)
	if err != nil {
		t.Fatalf("registry file missing: %v", err)
	}
	var raw struct {
		Enabled map[string]bool `json:"enabled"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("registry unreadable: %v", err)
	}
	if !raw.Enabled[alpha] {
		t.Fatalf("registry should contain enabled skill: %s", string(b))
	}
	res = list.Run(context.Background(), map[string]any{})
	if res.Kind != "success" {
		t.Fatalf("list after enable failed: %+v", res)
	}
	t.Logf("registry raw: %s", string(b))
	t.Logf("list data: %+v", res.Data)
	items := res.Data.(map[string]any)["skills"].([]map[string]any)
	for _, it := range items {
		if it["name"] == alpha && it["enabled"] != true {
			t.Fatalf("skill should be enabled: %+v", items)
		}
	}
	if res := manage.Run(context.Background(), map[string]any{"op": "disable", "name": alpha}); res.Kind != "success" {
		t.Fatalf("disable failed: %+v", res)
	}
}

func TestSkillsInstallRejectsEscape(t *testing.T) {
	mgr, root, _ := newManager(t)
	manage := &skillstool.SkillManageToolHandler{Manager: mgr}
	if res := manage.Run(context.Background(), map[string]any{"op": "install", "name": "beta", "path": "beta"}); res.Kind != "success" {
		t.Fatalf("install failed: %+v", res)
	}
	if res := manage.Run(context.Background(), map[string]any{"op": "install", "name": "evil", "path": filepath.Join(root, "..", "outside")}); res.ErrorKind == "" {
		t.Fatalf("escape should be rejected: %+v", res)
	}
}
