package main

import (
	"path/filepath"
	"testing"

	"numen/internal/adapter/eval/json"
	"numen/internal/core/eval"
)

func TestEvalValidate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cases.json")
	cs := eval.CaseSet{
		SchemaVersion: "1.0",
		Cases: []eval.GoldenCase{
			{ID: "c1", Category: "basic_chat", UserMessage: "hi"},
		},
	}
	if err := evaljson.WriteJSON(path, cs); err != nil {
		t.Fatal(err)
	}
	if err := evalValidate([]string{"--cases", path}); err != nil {
		t.Fatal(err)
	}
}

func TestEvalDiffWritesFile(t *testing.T) {
	basePath := filepath.Join(t.TempDir(), "base.json")
	currentPath := filepath.Join(t.TempDir(), "current.json")
	outPath := filepath.Join(t.TempDir(), "diff.json")
	base := eval.EvalReport{
		SchemaVersion: "1.0",
		Summary:       eval.MetricSet{E2ESuccessRate: eval.RateMetric{Value: testFloat64(0.7), Samples: 2}},
		Cases:         []eval.CaseReport{{CaseID: "c1", OK: false}},
	}
	current := eval.EvalReport{
		SchemaVersion: "1.0",
		Summary:       eval.MetricSet{E2ESuccessRate: eval.RateMetric{Value: testFloat64(0.9), Samples: 2}},
		Cases:         []eval.CaseReport{{CaseID: "c1", OK: true}},
	}
	if err := evaljson.WriteReport(basePath, base); err != nil {
		t.Fatal(err)
	}
	if err := evaljson.WriteReport(currentPath, current); err != nil {
		t.Fatal(err)
	}
	if err := evalDiff([]string{"--baseline", basePath, "--current", currentPath, "--out", outPath}); err != nil {
		t.Fatal(err)
	}
	if _, err := evaljson.LoadReport(basePath); err != nil {
		t.Fatal(err)
	}
}

func testFloat64(v float64) *float64 {
	return &v
}
