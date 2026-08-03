package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"numen/internal/adapter/cli"
	"numen/internal/adapter/http"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = runCmd(os.Args[2:])
	case "approval":
		err = approvalCmd(os.Args[2:])
	case "trace":
		err = traceCmd(os.Args[2:])
	case "tools":
		err = toolsCmd(os.Args[2:])
	case "artifact":
		err = artifactCmd(os.Args[2:])
	case "serve":
		err = serveCmd(os.Args[2:])
	default:
		usage()
		os.Exit(1)
	}
	if err != nil {
		cli.Failure("invalid", "COMMAND_ERROR", err.Error())
		os.Exit(1)
	}
}

func usage() {
	fmt.Println("usage: numen <run|approval|trace|tools|artifact|serve> ...")
}

func runCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("run subcommand required: start|status|cancel|traces")
	}
	switch args[0] {
	case "start":
		return runStart(args[1:])
	case "status":
		return runStatus(args[1:])
	case "cancel":
		return runCancel(args[1:])
	case "traces":
		return runTraces(args[1:])
	default:
		return fmt.Errorf("unknown run subcommand %q", args[0])
	}
}

func runStart(args []string) error {
	fs := flag.NewFlagSet("run start", flag.ContinueOnError)
	session := fs.String("session", "", "session id")
	user := fs.String("user", "", "user id")
	timeout := fs.String("timeout", "", "run timeout")
	toolTimeout := fs.String("tool-timeout", "", "tool timeout")
	toolsJSON := fs.String("tools", "[]", "tools json")
	enableToolsJSON := fs.String("enable-tools", "", "run-level enabled tool names (json array)")
	async := fs.Bool("async", false, "return immediately without waiting")
	storeMode := fs.String("store", "file", "memory|file")
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	baseDir := fs.String("base-dir", ".", "workspace base dir")
	enablement := fs.String("enablement", "", "enablement config file")
	allowOverwrite := fs.Bool("allow-tool-overwrite", false, "allow duplicate tool registration")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *session == "" || *user == "" {
		return fmt.Errorf("--session and --user required")
	}
	var rt, tt time.Duration
	var err error
	if *timeout != "" {
		if rt, err = time.ParseDuration(*timeout); err != nil {
			return err
		}
	}
	if *toolTimeout != "" {
		if tt, err = time.ParseDuration(*toolTimeout); err != nil {
			return err
		}
	}
	var calls []tool.Call
	if err := json.Unmarshal([]byte(*toolsJSON), &calls); err != nil {
		return fmt.Errorf("invalid --tools json: %w", err)
	}
	var enabled []string
	if *enableToolsJSON != "" {
		if err := json.Unmarshal([]byte(*enableToolsJSON), &enabled); err != nil {
			return fmt.Errorf("invalid --enable-tools json: %w", err)
		}
	}
	cfg := defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy(*baseDir))
	cfg.EnablementFile = *enablement
	cfg.AllowOverwrite = *allowOverwrite
	a, err := buildApp(cfg)
	if err != nil {
		return err
	}
	app := &cli.App{Runs: a.svc, Traces: a.stores.Traces, Approvals: a.stores.Approvals, Executions: a.executions, Artifacts: a.artifacts, Registry: a.registry, Enablement: a.enablement, Mode: a.stores.Mode}
	runID := app.StartWithTools(context.Background(), *session, *user, rt, tt, enabled, calls)
	if runID != "" && !*async {
		wait := 65 * time.Second
		if rt > 0 {
			wait = rt + 10*time.Second
		}
		app.Wait(context.Background(), runID, wait)
	}
	return nil
}

func runStatus(args []string) error {
	fs := flag.NewFlagSet("run status", flag.ContinueOnError)
	storeMode := fs.String("store", "file", "memory|file")
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	flags, pos := splitArgs(args)
	if err := fs.Parse(flags); err != nil {
		return err
	}
	id := ""
	if len(pos) > 0 {
		id = pos[0]
	}
	if id == "" {
		return fmt.Errorf("runId required")
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy(".")))
	if err != nil {
		return err
	}
	app := &cli.App{Runs: a.svc, Traces: a.stores.Traces, Approvals: a.stores.Approvals, Executions: a.executions, Artifacts: a.artifacts, Registry: a.registry, Enablement: a.enablement, Mode: a.stores.Mode}
	app.Status(id)
	return nil
}

func runCancel(args []string) error {
	fs := flag.NewFlagSet("run cancel", flag.ContinueOnError)
	storeMode := fs.String("store", "file", "memory|file")
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	flags, pos := splitArgs(args)
	if err := fs.Parse(flags); err != nil {
		return err
	}
	id := ""
	if len(pos) > 0 {
		id = pos[0]
	}
	if id == "" {
		return fmt.Errorf("runId required")
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy(".")))
	if err != nil {
		return err
	}
	app := &cli.App{Runs: a.svc, Traces: a.stores.Traces, Approvals: a.stores.Approvals, Executions: a.executions, Artifacts: a.artifacts, Registry: a.registry, Enablement: a.enablement, Mode: a.stores.Mode}
	app.Cancel(id)
	return nil
}

func runTraces(args []string) error {
	fs := flag.NewFlagSet("run traces", flag.ContinueOnError)
	storeMode := fs.String("store", "file", "memory|file")
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	flags, pos := splitArgs(args)
	if err := fs.Parse(flags); err != nil {
		return err
	}
	id := ""
	if len(pos) > 0 {
		id = pos[0]
	}
	if id == "" {
		return fmt.Errorf("runId required")
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy(".")))
	if err != nil {
		return err
	}
	app := &cli.App{Runs: a.svc, Traces: a.stores.Traces, Approvals: a.stores.Approvals, Executions: a.executions, Artifacts: a.artifacts, Registry: a.registry, Enablement: a.enablement, Mode: a.stores.Mode}
	app.RunTraces(id)
	return nil
}

func approvalCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("approval subcommand required: list|approve|reject")
	}
	flags, pos := splitArgs(args[1:])
	fs := flag.NewFlagSet("approval", flag.ContinueOnError)
	status := fs.String("status", "", "filter status")
	by := fs.String("by", "", "decider user id")
	storeMode := fs.String("store", "file", "memory|file")
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	if err := fs.Parse(flags); err != nil {
		return err
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy(".")))
	if err != nil {
		return err
	}
	app := &cli.App{Runs: a.svc, Traces: a.stores.Traces, Approvals: a.stores.Approvals, Executions: a.executions, Artifacts: a.artifacts, Registry: a.registry, Enablement: a.enablement, Mode: a.stores.Mode}
	switch args[0] {
	case "list":
		app.ApprovalList(*status)
	case "approve", "reject":
		if len(pos) == 0 || pos[0] == "" {
			return fmt.Errorf("approvalId required")
		}
		if *by == "" {
			return fmt.Errorf("--by required")
		}
		if args[0] == "approve" {
			app.ApprovalDecide(pos[0], *by, "approved")
		} else {
			app.ApprovalDecide(pos[0], *by, "rejected")
		}
	default:
		return fmt.Errorf("unknown approval subcommand %q", args[0])
	}
	return nil
}

func traceCmd(args []string) error {
	if len(args) < 2 || args[0] != "get" {
		return fmt.Errorf("usage: numen trace get <traceId>")
	}
	fs := flag.NewFlagSet("trace get", flag.ContinueOnError)
	storeMode := fs.String("store", "file", "memory|file")
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	flags, pos := splitArgs(args[1:])
	if err := fs.Parse(flags); err != nil {
		return err
	}
	id := ""
	if len(pos) > 0 {
		id = pos[0]
	}
	if id == "" {
		return fmt.Errorf("traceId required")
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy(".")))
	if err != nil {
		return err
	}
	app := &cli.App{Runs: a.svc, Traces: a.stores.Traces, Approvals: a.stores.Approvals, Executions: a.executions, Artifacts: a.artifacts, Registry: a.registry, Enablement: a.enablement, Mode: a.stores.Mode}
	app.TraceGet(id)
	return nil
}

func toolsCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("tools subcommand required: list|executions")
	}
	switch args[0] {
	case "list":
		return toolsList(args[1:])
	case "executions":
		return toolsExecutions(args[1:])
	default:
		return fmt.Errorf("unknown tools subcommand %q", args[0])
	}
}

func toolsList(args []string) error {
	fs := flag.NewFlagSet("tools list", flag.ContinueOnError)
	user := fs.String("user", "", "user id")
	session := fs.String("session", "", "session id")
	run := fs.String("run", "", "run id")
	enablement := fs.String("enablement", "", "enablement config file")
	storeMode := fs.String("store", "file", "memory|file")
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."))
	cfg.EnablementFile = *enablement
	a, err := buildApp(cfg)
	if err != nil {
		return err
	}
	app := &cli.App{Runs: a.svc, Traces: a.stores.Traces, Approvals: a.stores.Approvals, Executions: a.executions, Artifacts: a.artifacts, Registry: a.registry, Enablement: a.enablement, Mode: a.stores.Mode}
	app.ToolsList(*user, *session, *run, nil)
	return nil
}

func toolsExecutions(args []string) error {
	fs := flag.NewFlagSet("tools executions", flag.ContinueOnError)
	runID := fs.String("run", "", "run id")
	session := fs.String("session", "", "session id")
	toolName := fs.String("tool", "", "tool name")
	callID := fs.String("call", "", "call id")
	storeMode := fs.String("store", "file", "memory|file")
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	if err := fs.Parse(args); err != nil {
		return err
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy(".")))
	if err != nil {
		return err
	}
	app := &cli.App{Runs: a.svc, Traces: a.stores.Traces, Approvals: a.stores.Approvals, Executions: a.executions, Artifacts: a.artifacts, Registry: a.registry, Enablement: a.enablement, Mode: a.stores.Mode}
	app.ToolsExecutions(*runID, *session, *toolName, *callID)
	return nil
}

func artifactCmd(args []string) error {
	if len(args) == 0 || args[0] != "get" {
		return fmt.Errorf("usage: numen artifact get <artifactId>")
	}
	fs := flag.NewFlagSet("artifact get", flag.ContinueOnError)
	storeMode := fs.String("store", "file", "memory|file")
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	flags, pos := splitArgs(args[1:])
	if err := fs.Parse(flags); err != nil {
		return err
	}
	id := ""
	if len(pos) > 0 {
		id = pos[0]
	}
	if id == "" {
		return fmt.Errorf("artifactId required")
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy(".")))
	if err != nil {
		return err
	}
	app := &cli.App{Runs: a.svc, Traces: a.stores.Traces, Approvals: a.stores.Approvals, Executions: a.executions, Artifacts: a.artifacts, Registry: a.registry, Enablement: a.enablement, Mode: a.stores.Mode}
	app.ArtifactGet(id)
	return nil
}

func serveCmd(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8787", "listen address")
	baseDir := fs.String("base-dir", ".", "workspace base dir")
	storeMode := fs.String("store", "file", "memory|file")
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	enablement := fs.String("enablement", "", "enablement config file")
	allowOverwrite := fs.Bool("allow-tool-overwrite", false, "allow duplicate tool registration")
	maxRead := fs.Int64("max-read-bytes", sandbox.DefaultMaxBytes, "max read bytes")
	maxWrite := fs.Int64("max-write-bytes", sandbox.DefaultMaxBytes, "max write bytes")
	encodings := fs.String("allowed-encodings", sandbox.DefaultEncoding, "allowed encodings (comma separated)")
	formats := fs.String("write-formats", strings.Join(sandbox.DefaultWriteFormats, ","), "allowed write formats")
	if err := fs.Parse(args); err != nil {
		return err
	}
	policy := sandbox.DefaultPolicy(*baseDir)
	policy.MaxReadBytes = *maxRead
	policy.MaxWriteBytes = *maxWrite
	policy.AllowedEncodings = splitList(*encodings)
	policy.AllowedWriteFormats = splitList(*formats)
	if err := policy.Validate(); err != nil {
		return err
	}
	cfg := defaultAppConfig(*storeMode, *dataDir, policy)
	cfg.EnablementFile = *enablement
	cfg.AllowOverwrite = *allowOverwrite
	a, err := buildApp(cfg)
	if err != nil {
		return err
	}
	srv := httpapi.New(*addr, &httpapi.App{
		Runs:       a.svc,
		Traces:     a.stores.Traces,
		Approvals:  a.stores.Approvals,
		Executions: a.executions,
		Artifacts:  a.artifacts,
		Registry:   a.registry,
		Enablement: a.enablement,
		Mode:       a.stores.Mode,
	})
	fmt.Printf("numen serving on %s (store=%s, baseDir=%s)\n", *addr, a.stores.Mode, policy.BaseDir)
	return srv.ListenAndServe()
}

func splitList(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// splitArgs separates flags and positional args regardless of order.
func splitArgs(args []string) (flags, pos []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			if !strings.Contains(a, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				flags = append(flags, args[i+1])
				i++
			}
		} else {
			pos = append(pos, a)
		}
	}
	return flags, pos
}
