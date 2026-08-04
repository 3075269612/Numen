package eval

import (
	"context"
	"sync"
	"time"
)

// RunConfig controls one evaluation run.
type RunConfig struct {
	Driver        string
	BaseURL       string
	UserID        string
	SessionPrefix string
	Timeout       time.Duration
	ToolTimeout   time.Duration
	MaxModelCalls int
	MaxToolCalls  int
	Concurrency   int
	ReviewWait    time.Duration
	Judge         Judge
	Snapshot      Snapshot
	Baseline      *EvalReport
	Tolerance     BaselineTolerance
	CLIPath       string
	StoreMode     string
	DataDir       string
}

// Driver runs one golden case against a real agent through a public interface.
type Driver interface {
	Run(context.Context, GoldenCase, RunConfig) (RunOutcome, error)
}

// EvalRunner orchestrates case execution, scoring, judging, and report assembly.
type EvalRunner struct {
	Driver Driver
	Judge  Judge
	Now    func() time.Time
}

type runResult struct {
	outcome RunOutcome
	score   CaseScore
	judge   *JudgeScore
	err     error
}

// Run executes a validated case set and returns the evaluation report.
func (r *EvalRunner) Run(ctx context.Context, cs CaseSet, cfg RunConfig) (EvalReport, error) {
	if err := ValidateCaseSet(cs); err != nil {
		return EvalReport{}, err
	}
	if r.Driver == nil {
		return EvalReport{}, errNoDriver
	}
	if cfg.UserID == "" {
		cfg.UserID = "eval-user"
	}
	if cfg.SessionPrefix == "" {
		cfg.SessionPrefix = "eval-"
	}
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}

	results := make([]runResult, len(cs.Cases))
	if cfg.Concurrency > 1 {
		r.runParallel(ctx, cs, cfg, results)
	} else {
		for i, c := range cs.Cases {
			results[i] = r.runOne(ctx, c, cfg)
		}
	}

	judgeSamples := map[string][]JudgeScore{}
	judgeEnabled := cfg.Judge != nil && cfg.Judge.Enabled()
	reports := make([]CaseReport, 0, len(cs.Cases))
	for i, c := range cs.Cases {
		res := results[i]
		if res.err != nil {
			res.outcome = RunOutcome{CaseID: c.ID, Status: "failed", Error: res.err.Error()}
			res.score = ScoreCase(c, res.outcome)
		}
		if res.judge != nil {
			judgeSamples[c.ID] = append(judgeSamples[c.ID], *res.judge)
		}
		reports = append(reports, NewCaseReport(c, res.outcome, res.score, res.judge))
	}

	summary := BuildMetricSet(cs.Cases, collectOutcomes(cs.Cases, results), collectScores(cs.Cases, results), judgeSamples, judgeEnabled)
	report := EvalReport{
		SchemaVersion: "1.0",
		GeneratedAt:   now().UTC(),
		Snapshot:      cfg.Snapshot,
		Execution: ExecutionInfo{
			Driver:      cfg.Driver,
			Mode:        executionMode(cfg.Concurrency),
			Concurrency: cfg.Concurrency,
			BaseURL:     cfg.BaseURL,
		},
		Summary:     summary,
		LayerMatrix: BuildLayerMatrix(cs.Cases, reports),
		Cases:       reports,
	}
	if cfg.Baseline != nil {
		tol := cfg.Tolerance
		if tol.Rates == 0 {
			tol = DefaultBaselineTolerance()
		}
		diff, err := Diff(*cfg.Baseline, report, tol)
		if err != nil {
			return EvalReport{}, err
		}
		report.Diff = &diff
	}
	return report, nil
}

func (r *EvalRunner) runOne(ctx context.Context, c GoldenCase, cfg RunConfig) runResult {
	outcome, err := r.Driver.Run(ctx, c, cfg)
	if err != nil && outcome.Error == "" {
		outcome.Error = err.Error()
	}
	res := runResult{outcome: outcome, score: ScoreCase(c, outcome), err: err}
	if err == nil && cfg.Judge != nil && cfg.Judge.Enabled() {
		score, judgeErr := cfg.Judge.Score(ctx, c, outcome)
		if judgeErr == nil {
			res.judge = score
		}
	}
	return res
}

func (r *EvalRunner) runParallel(ctx context.Context, cs CaseSet, cfg RunConfig, results []runResult) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, cfg.Concurrency)
	for i, c := range cs.Cases {
		wg.Add(1)
		go func(i int, c GoldenCase) {
			defer wg.Done()
			sem <- struct{}{}
			results[i] = r.runOne(ctx, c, cfg)
			<-sem
		}(i, c)
	}
	wg.Wait()
}

func collectOutcomes(cases []GoldenCase, results []runResult) []RunOutcome {
	out := make([]RunOutcome, len(cases))
	for i := range cases {
		out[i] = results[i].outcome
	}
	return out
}

func collectScores(cases []GoldenCase, results []runResult) []CaseScore {
	out := make([]CaseScore, len(cases))
	for i := range cases {
		out[i] = results[i].score
	}
	return out
}

func executionMode(concurrency int) string {
	if concurrency > 1 {
		return "concurrent"
	}
	return "sequential"
}

var errNoDriver = &evalError{msg: "eval driver not configured"}

type evalError struct{ msg string }

func (e *evalError) Error() string { return e.msg }
