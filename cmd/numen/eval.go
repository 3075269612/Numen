package main

import (
	"context"
	"flag"
	"fmt"
	"time"

	"numen/internal/adapter/cli"
	"numen/internal/adapter/eval/cli"
	"numen/internal/adapter/eval/http"
	"numen/internal/adapter/eval/json"
	"numen/internal/adapter/eval/judge"
	"numen/internal/core/eval"
)

func evalCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("eval subcommand required: validate|run|diff")
	}
	switch args[0] {
	case "validate":
		return evalValidate(args[1:])
	case "run":
		return evalRun(args[1:])
	case "diff":
		return evalDiff(args[1:])
	default:
		return fmt.Errorf("unknown eval subcommand %q", args[0])
	}
}

func evalValidate(args []string) error {
	fs := flag.NewFlagSet("eval validate", flag.ContinueOnError)
	casesPath := fs.String("cases", "", "golden cases file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *casesPath == "" {
		return fmt.Errorf("--cases required")
	}
	cs, err := evaljson.LoadCases(*casesPath)
	if err != nil {
		return err
	}
	if err := eval.ValidateCaseSet(cs); err != nil {
		return err
	}
	cli.Success(map[string]any{"valid": true, "count": len(cs.Cases)})
	return nil
}

func evalRun(args []string) error {
	fs := flag.NewFlagSet("eval run", flag.ContinueOnError)
	casesPath := fs.String("cases", "", "golden cases file")
	outPath := fs.String("out", "eval-report.json", "report output path")
	baseURL := fs.String("base-url", "", "agent HTTP base URL")
	driverName := fs.String("driver", "rest", "rest|cli")
	userID := fs.String("user", "eval-user", "user id")
	sessionPrefix := fs.String("session-prefix", "eval-", "session id prefix")
	timeout := fs.String("timeout", "", "run timeout")
	toolTimeout := fs.String("tool-timeout", "", "tool timeout")
	maxModelCalls := fs.Int("max-model-calls", 30, "max model calls")
	maxToolCalls := fs.Int("max-tool-calls", 100, "max tool calls")
	concurrency := fs.Int("concurrency", 0, "concurrency; 0 means sequential")
	reviewWait := fs.String("review-wait", "8s", "review trigger observation window")
	baselinePath := fs.String("baseline", "", "baseline report path")
	tolerance := fs.Float64("tolerance", 0, "rates tolerance override")
	latencyTolerance := fs.Float64("latency-tolerance", 0, "latency relative tolerance override")
	tokenTolerance := fs.Float64("token-tolerance", 0, "token relative tolerance override")
	judgeBaseURL := fs.String("judge-base-url", "", "judge base URL")
	judgeAPIKey := fs.String("judge-api-key", "", "judge API key")
	judgeModel := fs.String("judge-model", "", "judge model")
	judgeSamples := fs.Int("judge-samples", 3, "judge samples")
	storeMode := fs.String("store", "memory", "memory|file")
	dataDir := fs.String("data-dir", "", "data dir for cli driver")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *casesPath == "" {
		return fmt.Errorf("--cases required")
	}
	if *driverName != "rest" && *driverName != "cli" {
		return fmt.Errorf("unknown driver %q", *driverName)
	}
	cs, err := evaljson.LoadCases(*casesPath)
	if err != nil {
		return err
	}

	var driver eval.Driver
	switch *driverName {
	case "rest":
		if *baseURL == "" {
			return fmt.Errorf("--base-url required for rest driver")
		}
		driver = &evalhttp.Driver{}
	case "cli":
		driver = &evalcli.Driver{}
	}

	var judge eval.Judge
	if *judgeBaseURL != "" && *judgeModel != "" {
		judge = &evaljudge.Client{
			BaseURL: *judgeBaseURL,
			APIKey:  *judgeAPIKey,
			Model:   *judgeModel,
			Samples: *judgeSamples,
		}
	}

	cfg := eval.RunConfig{
		Driver:        *driverName,
		BaseURL:       *baseURL,
		UserID:        *userID,
		SessionPrefix: *sessionPrefix,
		MaxModelCalls: *maxModelCalls,
		MaxToolCalls:  *maxToolCalls,
		Concurrency:   *concurrency,
		Judge:         judge,
		StoreMode:     *storeMode,
		DataDir:       *dataDir,
	}
	if *timeout != "" {
		if cfg.Timeout, err = time.ParseDuration(*timeout); err != nil {
			return fmt.Errorf("invalid --timeout: %w", err)
		}
	}
	if *toolTimeout != "" {
		if cfg.ToolTimeout, err = time.ParseDuration(*toolTimeout); err != nil {
			return fmt.Errorf("invalid --tool-timeout: %w", err)
		}
	}
	if *reviewWait != "" {
		if cfg.ReviewWait, err = time.ParseDuration(*reviewWait); err != nil {
			return fmt.Errorf("invalid --review-wait: %w", err)
		}
	}
	if *tolerance > 0 || *latencyTolerance > 0 || *tokenTolerance > 0 {
		tol := eval.DefaultBaselineTolerance()
		if *tolerance > 0 {
			tol.Rates = *tolerance
		}
		if *latencyTolerance > 0 {
			tol.LatencyRelative = *latencyTolerance
		}
		if *tokenTolerance > 0 {
			tol.TokenRelative = *tokenTolerance
		}
		cfg.Tolerance = tol
	}
	if *baselinePath != "" {
		base, err := evaljson.LoadReport(*baselinePath)
		if err != nil {
			return err
		}
		cfg.Baseline = &base
	}

	ctx := context.Background()
	if *driverName == "rest" {
		cfg.Snapshot = driver.(*evalhttp.Driver).Snapshot(ctx, *baseURL)
	} else {
		cfg.Snapshot = eval.Snapshot{AgentVersion: version, Model: modelName, Recorded: version != ""}
	}

	runner := &eval.EvalRunner{Driver: driver, Judge: judge}
	report, err := runner.Run(ctx, cs, cfg)
	if err != nil {
		return err
	}
	if err := evaljson.WriteReport(*outPath, report); err != nil {
		return err
	}
	cli.EvalSummary(report)
	fmt.Printf("report written to %s\n", *outPath)
	return nil
}

func evalDiff(args []string) error {
	fs := flag.NewFlagSet("eval diff", flag.ContinueOnError)
	basePath := fs.String("baseline", "", "baseline report")
	currentPath := fs.String("current", "", "current report")
	outPath := fs.String("out", "eval-diff.json", "diff output path")
	tolerance := fs.Float64("tolerance", 0, "rates tolerance override")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *basePath == "" || *currentPath == "" {
		return fmt.Errorf("--baseline and --current required")
	}
	base, err := evaljson.LoadReport(*basePath)
	if err != nil {
		return err
	}
	current, err := evaljson.LoadReport(*currentPath)
	if err != nil {
		return err
	}
	tol := eval.DefaultBaselineTolerance()
	if *tolerance > 0 {
		tol.Rates = *tolerance
	}
	diff, err := eval.Diff(base, current, tol)
	if err != nil {
		return err
	}
	if err := evaljson.WriteJSON(*outPath, diff); err != nil {
		return err
	}
	cli.Success(diff)
	return nil
}
