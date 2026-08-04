package eval

import "testing"

func TestDiffImprovementRegressionUnchanged(t *testing.T) {
	base := EvalReport{
		Summary: MetricSet{
			E2ESuccessRate: RateMetric{Value: float64Ptr(0.70), Samples: 10},
			TotalLatency:   LatencySummary{Avg: float64Ptr(1100), Samples: 10},
		},
		Cases: []CaseReport{{CaseID: "c1", OK: false}},
	}
	current := EvalReport{
		Summary: MetricSet{
			E2ESuccessRate: RateMetric{Value: float64Ptr(0.80), Samples: 10},
			TotalLatency:   LatencySummary{Avg: float64Ptr(900), Samples: 10},
		},
		Cases: []CaseReport{{CaseID: "c1", OK: true}},
	}
	diff, err := Diff(base, current, DefaultBaselineTolerance())
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Cases) != 1 || !diff.Cases[0].Changed {
		t.Fatalf("expected changed case, got %+v", diff.Cases)
	}
	statuses := map[string]string{}
	for _, m := range diff.Metrics {
		statuses[m.Key] = m.Status
	}
	if statuses["e2e_success_rate"] != "improvement" {
		t.Fatalf("expected e2e improvement, got %+v", statuses)
	}
	if statuses["total_latency_ms_avg"] != "improvement" {
		t.Fatalf("expected latency improvement, got %+v", statuses)
	}
}
