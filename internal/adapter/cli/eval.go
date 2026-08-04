package cli

import "numen/internal/core/eval"

// EvalSummary prints the machine-readable evaluation summary to stdout.
func EvalSummary(report eval.EvalReport) {
	Success(map[string]any{
		"execution":   report.Execution,
		"summary":     report.Summary,
		"layerMatrix": report.LayerMatrix,
	})
}
