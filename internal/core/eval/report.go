package eval

import "time"

// Snapshot records the agent version and configuration observed during eval.
type Snapshot struct {
	AgentVersion string            `json:"agentVersion,omitempty"`
	Model        string            `json:"model,omitempty"`
	Tools        []string          `json:"tools,omitempty"`
	KeyConfig    map[string]string `json:"keyConfig,omitempty"`
	Recorded     bool              `json:"recorded"`
}

// ExecutionInfo records how the evaluation run was executed.
type ExecutionInfo struct {
	Driver      string `json:"driver"`
	Mode        string `json:"mode"`
	Concurrency int    `json:"concurrency"`
	BaseURL     string `json:"baseURL,omitempty"`
}

// CaseReport is the per-case row in an evaluation report.
type CaseReport struct {
	CaseID              string      `json:"caseId"`
	RunID               string      `json:"runId,omitempty"`
	SessionID           string      `json:"sessionId,omitempty"`
	OK                  bool        `json:"ok"`
	CalledTools         []string    `json:"calledTools,omitempty"`
	ToolSelectionPass   *bool       `json:"toolSelectionPass,omitempty"`
	ParamPass           *bool       `json:"paramPass,omitempty"`
	NoToolPass          *bool       `json:"noToolPass,omitempty"`
	AssertPass          *bool       `json:"assertPass,omitempty"`
	ToolLoopPass        *bool       `json:"toolLoopPass,omitempty"`
	ReviewTriggerPass   *bool       `json:"reviewTriggerPass,omitempty"`
	FirstTokenLatencyMs *int64      `json:"firstTokenLatencyMs,omitempty"`
	TotalLatencyMs      *int64      `json:"totalLatencyMs,omitempty"`
	Tokens              int         `json:"tokens"`
	Layers              []string    `json:"layers,omitempty"`
	Judge               *JudgeScore `json:"judge,omitempty"`
	Error               string      `json:"error,omitempty"`
}

// LayerStatus summarizes one ETCLOVG layer in the seven-layer matrix.
type LayerStatus struct {
	Layer          string   `json:"layer"`
	CoveredCases   int      `json:"coveredCases"`
	UncoveredCases int      `json:"uncoveredCases"`
	PassRate       *float64 `json:"passRate,omitempty"`
}

// LayerCompletenessMatrix is the report section that makes seven-layer
// completeness directly inspectable.
type LayerCompletenessMatrix struct {
	Layers []LayerStatus `json:"layers"`
}

// EvalReport is the complete evaluation output written as JSON.
type EvalReport struct {
	SchemaVersion string                  `json:"schemaVersion"`
	GeneratedAt   time.Time               `json:"generatedAt"`
	Snapshot      Snapshot                `json:"snapshot"`
	Execution     ExecutionInfo           `json:"execution"`
	Summary       MetricSet               `json:"summary"`
	LayerMatrix   LayerCompletenessMatrix `json:"layerMatrix"`
	Cases         []CaseReport            `json:"cases"`
	Diff          *BaselineDiff           `json:"diff,omitempty"`
}

var layerOrder = []string{
	"Execution", "Tooling", "Context", "Lifecycle",
	"Observability", "Verification", "Governance",
}

// NewCaseReport assembles one report row from a case, outcome, score, and judge.
func NewCaseReport(c GoldenCase, o RunOutcome, s CaseScore, judge *JudgeScore) CaseReport {
	rep := CaseReport{
		CaseID:              c.ID,
		RunID:               o.RunID,
		SessionID:           o.SessionID,
		OK:                  s.E2EPass,
		CalledTools:         o.ToolNames(),
		FirstTokenLatencyMs: o.FirstTokenLatency,
		Tokens:              o.InputTokens + o.OutputTokens,
		Layers:              c.LayerTags(),
		Judge:               judge,
		Error:               o.Error,
	}
	if o.TotalLatencyMs > 0 {
		v := o.TotalLatencyMs
		rep.TotalLatencyMs = &v
	}
	if s.ToolSelectionApplicable {
		v := s.ToolSelectionPass
		rep.ToolSelectionPass = &v
	}
	if s.ParameterApplicable {
		v := s.ParameterPass
		rep.ParamPass = &v
	}
	if s.NoToolApplicable {
		v := s.NoToolPass
		rep.NoToolPass = &v
	}
	if s.AssertApplicable {
		v := s.AssertPass
		rep.AssertPass = &v
	}
	if s.ToolLoopApplicable {
		v := s.ToolLoopPass
		rep.ToolLoopPass = &v
	}
	if s.ReviewApplicable {
		v := s.ReviewPass
		rep.ReviewTriggerPass = &v
	}
	return rep
}

// BuildLayerMatrix computes the seven-layer completeness matrix for a case set.
func BuildLayerMatrix(cases []GoldenCase, reports []CaseReport) LayerCompletenessMatrix {
	byID := map[string]CaseReport{}
	for _, rep := range reports {
		byID[rep.CaseID] = rep
	}
	layers := make([]LayerStatus, 0, len(layerOrder))
	for _, layer := range layerOrder {
		covered := 0
		passed := 0
		for _, c := range cases {
			if !containsString(c.LayerTags(), layer) {
				continue
			}
			covered++
			if rep, ok := byID[c.ID]; ok && rep.OK {
				passed++
			}
		}
		st := LayerStatus{
			Layer:          layer,
			CoveredCases:   covered,
			UncoveredCases: len(cases) - covered,
		}
		if covered > 0 {
			v := round3(float64(passed) / float64(covered))
			st.PassRate = &v
		}
		layers = append(layers, st)
	}
	return LayerCompletenessMatrix{Layers: layers}
}

func containsString(items []string, want string) bool {
	for _, s := range items {
		if s == want {
			return true
		}
	}
	return false
}
