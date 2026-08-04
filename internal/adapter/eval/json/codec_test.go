package evaljson

import (
	"path/filepath"
	"testing"

	"numen/internal/core/eval"
)

func TestWriteAndLoadReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	rep := eval.EvalReport{SchemaVersion: "1.0", Summary: eval.MetricSet{}}
	if err := WriteReport(path, rep); err != nil {
		t.Fatal(err)
	}
	got, err := LoadReport(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.SchemaVersion != "1.0" {
		t.Fatalf("expected schema 1.0, got %q", got.SchemaVersion)
	}
}

func TestLoadCasesInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cases.json")
	if err := WriteJSON(path, map[string]any{"schemaVersion": "1.0"}); err != nil {
		t.Fatal(err)
	}
	cs, err := LoadCases(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := eval.ValidateCaseSet(cs); err == nil {
		t.Fatal("expected validation error for missing cases")
	}
}
