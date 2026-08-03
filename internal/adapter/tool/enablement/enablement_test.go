package enablement_test

import (
	"os"
	"path/filepath"
	"testing"

	"numen/internal/adapter/tool/enablement"
	"numen/internal/core/tool"
)

func TestIntersectionSemantics(t *testing.T) {
	e := &tool.Enablement{
		User:    map[string][]string{"u1": {"calculator", "note", "file_read"}},
		Session: map[string][]string{"s1": {"calculator", "file_read"}},
	}
	if !e.IsEnabled("calculator", "u1", "s1", "r1", nil) {
		t.Fatal("calculator should be enabled by intersection")
	}
	if e.IsEnabled("note", "u1", "s1", "r1", nil) {
		t.Fatal("note should be disabled by session layer")
	}
	if !e.IsEnabled("file_read", "u2", "s1", "r1", nil) {
		t.Fatal("missing user scope is an empty layer and should not restrict")
	}
	e.User["u2"] = []string{"note"}
	if e.IsEnabled("file_read", "u2", "s1", "r1", nil) {
		t.Fatal("file_read should be disabled for user scoped to note only")
	}
	if !e.IsEnabled("calculator", "u1", "s1", "r1", []string{"calculator"}) {
		t.Fatal("run-level list should intersect")
	}
	if e.IsEnabled("calculator", "u1", "s1", "r1", []string{"note"}) {
		t.Fatal("run-level list should restrict")
	}
}

func TestEmptyLayersDoNotRestrict(t *testing.T) {
	e := &tool.Enablement{User: map[string][]string{}}
	if !e.IsEnabled("calculator", "u1", "s1", "r1", nil) {
		t.Fatal("empty layers should not restrict")
	}
}

func TestValidateRejectsUnknownTool(t *testing.T) {
	e := &tool.Enablement{
		Session: map[string][]string{"s1": {"nope"}},
	}
	if err := enablement.Validate(e, []string{"calculator", "note"}); err == nil {
		t.Fatal("unknown tool should be rejected")
	}
}

func TestLoadMissingFileYieldsEmptyPolicy(t *testing.T) {
	e, err := enablement.Load(filepath.Join(os.TempDir(), "does-not-exist.json"))
	if err != nil {
		t.Fatal(err)
	}
	if e == nil || e.IsEnabled("calculator", "u1", "s1", "r1", nil) != true {
		t.Fatalf("missing file should allow all: %+v", e)
	}
}
