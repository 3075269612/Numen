package cli

import (
	"io"
	"os"
	"strings"
	"testing"

	"numen/internal/core/eval"
)

func TestEvalSummaryOutput(t *testing.T) {
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	EvalSummary(eval.EvalReport{
		Execution:   eval.ExecutionInfo{Driver: "rest", Mode: "sequential"},
		Summary:     eval.MetricSet{},
		LayerMatrix: eval.LayerCompletenessMatrix{},
	})
	_ = w.Close()
	os.Stdout = old
	out, _ := io.ReadAll(r)
	text := string(out)
	for _, key := range []string{`"execution"`, `"summary"`, `"layerMatrix"`} {
		if !strings.Contains(text, key) {
			t.Fatalf("missing %s in output: %s", key, text)
		}
	}
}
