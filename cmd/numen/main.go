package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	attachmentadapter "numen/internal/adapter/attachment"
	"numen/internal/adapter/cli"
	adaptergovernance "numen/internal/adapter/governance"
	"numen/internal/adapter/http"
	adaptermcp "numen/internal/adapter/mcp"
	corectx "numen/internal/core/context"
	"numen/internal/core/governance"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

var (
	version   = "dev"
	modelName = "deterministic"
)

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	if os.Args[1] == "--version" || os.Args[1] == "-version" {
		fmt.Println(version)
		return
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = runCmd(os.Args[2:])
	case "chat":
		err = chatCmd(os.Args[2:])
	case "approval":
		err = approvalCmd(os.Args[2:])
	case "trace":
		err = traceCmd(os.Args[2:])
	case "traces":
		err = tracesCmd(os.Args[2:])
	case "tools":
		err = toolsCmd(os.Args[2:])
	case "artifact":
		err = artifactCmd(os.Args[2:])
	case "sessions":
		err = sessionsCmd(os.Args[2:])
	case "context":
		err = contextCmd(os.Args[2:])
	case "memory":
		err = memoryCmd(os.Args[2:])
	case "skills":
		err = skillsCmd(os.Args[2:])
	case "reviews":
		err = reviewsCmd(os.Args[2:])
	case "roles":
		err = rolesCmd(os.Args[2:])
	case "styles":
		err = stylesCmd(os.Args[2:])
	case "automation":
		err = automationCmd(os.Args[2:])
	case "eval":
		err = evalCmd(os.Args[2:])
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
	fmt.Println("usage: numen <run|approval|trace|traces|tools|artifact|sessions|context|memory|skills|reviews|roles|styles|automation|eval|serve> ...")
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
	case "interrupt":
		return runInterrupt(args[1:])
	case "resume":
		return runResume(args[1:])
	case "traces":
		return runTraces(args[1:])
	default:
		return fmt.Errorf("unknown run subcommand %q", args[0])
	}
}

func chatCmd(args []string) error {
	fs := flag.NewFlagSet("chat", flag.ContinueOnError)
	session := fs.String("session", "", "session id")
	user := fs.String("user", "", "user id")
	role := fs.String("role", "default", "role id")
	message := fs.String("message", "", "message text")
	instructions := fs.String("instructions", "", "temporary instructions")
	enableToolsJSON := fs.String("enable-tools", "", "run-level enabled tool names (json array)")
	maxModelCalls := fs.Int("max-model-calls", 0, "max model calls per run")
	maxToolCalls := fs.Int("max-tool-calls", 0, "max tool calls per run")
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	governancePath := fs.String("governance", "", "governance config json")
	model := fs.String("model", modelName, "model provider (deterministic|openai)")
	modelConfig := fs.String("model-config", "", "model config file for openai")
	semanticConfig := fs.String("semantic-config", "", "semantic service config file")
	reviewConfig := fs.String("review-config", "", "review config file")
	mcpConfig := fs.String("mcp-config", "", "mcp config json")
	var attachPaths stringList
	fs.Var(&attachPaths, "attach", "image attachment path inside baseDir (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *session == "" || *user == "" {
		return fmt.Errorf("--session and --user required")
	}
	var enabled []string
	if *enableToolsJSON != "" {
		if err := json.Unmarshal([]byte(*enableToolsJSON), &enabled); err != nil {
			return fmt.Errorf("invalid --enable-tools json: %w", err)
		}
	}
	cfg := defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL)
	cfg.Model = *model
	cfg.ModelConfigPath = *modelConfig
	cfg.SemanticConfigPath = *semanticConfig
	cfg.ReviewConfigPath = *reviewConfig
	if err := applyMcpConfig(&cfg, *mcpConfig); err != nil {
		return err
	}
	a, err := buildApp(cfg)
	if err != nil {
		return err
	}
	if *governancePath != "" {
		gc, lerr := loadGovernanceConfig(*governancePath, ".")
		if lerr != nil {
			return lerr
		}
		cfg.Governance = gc
		a, err = buildApp(cfg)
		if err != nil {
			return err
		}
	}
	attachments, err := loadChatAttachments(a, *session, *user, cfg.Policy, attachPaths)
	if err != nil {
		return err
	}
	cliApp(a).ChatWithRole(context.Background(), *session, *user, *role, *message, *instructions, attachments, *maxModelCalls, *maxToolCalls)
	return nil
}

func loadChatAttachments(a *app, session, user string, policy sandbox.Policy, paths []string) ([]corectx.AttachmentInput, error) {
	var out []corectx.AttachmentInput
	for _, rel := range paths {
		att, err := attachmentadapter.LoadPath(policy.BaseDir, rel, policy)
		if err != nil {
			code, message := "INVALID_ATTACHMENT", err.Error()
			if ae, ok := err.(*attachmentadapter.Error); ok {
				code, message = ae.Code, ae.Message
			}
			if a != nil && a.stores != nil {
				_ = a.stores.Traces.Append(run.Trace{
					TraceID:   run.NewTraceID(),
					SessionID: session,
					UserID:    user,
					EventType: run.EventAttachmentRejected,
					Kind:      "attachment",
					Action:    "attachment_rejected",
					Detail:    map[string]any{"code": code, "message": message, "ref": rel},
					Timestamp: time.Now(),
				})
			}
			return nil, fmt.Errorf("attach %s: %w", rel, err)
		}
		out = append(out, att)
	}
	return out, nil
}

func runStart(args []string) error {
	fs := flag.NewFlagSet("run start", flag.ContinueOnError)
	session := fs.String("session", "", "session id")
	user := fs.String("user", "", "user id")
	role := fs.String("role", "default", "role id")
	timeout := fs.String("timeout", "", "run timeout")
	toolTimeout := fs.String("tool-timeout", "", "tool timeout")
	toolsJSON := fs.String("tools", "[]", "tools json")
	enableToolsJSON := fs.String("enable-tools", "", "run-level enabled tool names (json array)")
	async := fs.Bool("async", false, "return immediately without waiting")
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	governancePath := fs.String("governance", "", "governance config json")
	baseDir := fs.String("base-dir", ".", "workspace base dir")
	enablement := fs.String("enablement", "", "enablement config file")
	allowOverwrite := fs.Bool("allow-tool-overwrite", false, "allow duplicate tool registration")
	reviewEnabled := fs.Bool("review-enabled", true, "run background review after each run")
	model := fs.String("model", modelName, "model provider (deterministic|openai)")
	modelConfig := fs.String("model-config", "", "model config file for openai")
	semanticConfig := fs.String("semantic-config", "", "semantic service config file")
	reviewConfig := fs.String("review-config", "", "review config file")
	mcpConfig := fs.String("mcp-config", "", "mcp config json")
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
	cfg := defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy(*baseDir), *dbURL)
	cfg.EnablementFile = *enablement
	cfg.AllowOverwrite = *allowOverwrite
	cfg.ReviewEnabled = *reviewEnabled
	cfg.Model = *model
	cfg.ModelConfigPath = *modelConfig
	cfg.SemanticConfigPath = *semanticConfig
	cfg.ReviewConfigPath = *reviewConfig
	if err := applyMcpConfig(&cfg, *mcpConfig); err != nil {
		return err
	}
	if *governancePath != "" {
		gc, lerr := loadGovernanceConfig(*governancePath, *baseDir)
		if lerr != nil {
			return lerr
		}
		cfg.Governance = gc
	}
	a, err := buildApp(cfg)
	if err != nil {
		return err
	}
	app := cliApp(a)
	runID := app.StartWithToolsAndRole(context.Background(), *session, *user, *role, rt, tt, enabled, calls)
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
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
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
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	app := cliApp(a)
	app.Status(id)
	return nil
}

func runCancel(args []string) error {
	fs := flag.NewFlagSet("run cancel", flag.ContinueOnError)
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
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
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	app := cliApp(a)
	app.CancelRun(id)
	return nil
}

func runInterrupt(args []string) error {
	fs := flag.NewFlagSet("run interrupt", flag.ContinueOnError)
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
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
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	cliApp(a).InterruptRun(id)
	return nil
}

func runResume(args []string) error {
	fs := flag.NewFlagSet("run resume", flag.ContinueOnError)
	instructions := fs.String("instructions", "", "temporary instructions for resumed run")
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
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
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	cliApp(a).ResumeRun(id, *instructions)
	return nil
}

func runTraces(args []string) error {
	fs := flag.NewFlagSet("run traces", flag.ContinueOnError)
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	page := fs.Int("page", 1, "page number")
	pageSize := fs.Int("page-size", 100, "page size (max 500)")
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
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	app := cliApp(a)
	app.RunTraces(id, *page, *pageSize)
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
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	if err := fs.Parse(flags); err != nil {
		return err
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	app := cliApp(a)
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
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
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
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	app := cliApp(a)
	app.TraceGet(id)
	return nil
}

func tracesCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("traces subcommand required: session|all")
	}
	switch args[0] {
	case "session":
		return tracesSession(args[1:])
	case "all":
		return tracesAll(args[1:])
	default:
		return fmt.Errorf("unknown traces subcommand %q", args[0])
	}
}

func tracesSession(args []string) error {
	fs := flag.NewFlagSet("traces session", flag.ContinueOnError)
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	page := fs.Int("page", 1, "page number")
	pageSize := fs.Int("page-size", 100, "page size (max 500)")
	flags, pos := splitArgs(args[1:])
	if err := fs.Parse(flags); err != nil {
		return err
	}
	if len(pos) == 0 {
		return fmt.Errorf("sessionId required")
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	cliApp(a).SessionTraces(pos[0], *page, *pageSize)
	return nil
}

func tracesAll(args []string) error {
	fs := flag.NewFlagSet("traces all", flag.ContinueOnError)
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	page := fs.Int("page", 1, "page number")
	pageSize := fs.Int("page-size", 100, "page size (max 500)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	cliApp(a).AllTraces(*page, *pageSize)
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
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	mcpConfig := fs.String("mcp-config", "", "mcp config json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL)
	cfg.EnablementFile = *enablement
	if err := applyMcpConfig(&cfg, *mcpConfig); err != nil {
		return err
	}
	a, err := buildApp(cfg)
	if err != nil {
		return err
	}
	app := cliApp(a)
	app.ToolsList(*user, *session, *run, nil)
	return nil
}

func toolsExecutions(args []string) error {
	fs := flag.NewFlagSet("tools executions", flag.ContinueOnError)
	runID := fs.String("run", "", "run id")
	session := fs.String("session", "", "session id")
	toolName := fs.String("tool", "", "tool name")
	callID := fs.String("call", "", "call id")
	page := fs.Int("page", 1, "page number")
	pageSize := fs.Int("page-size", 100, "page size (max 500)")
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	if err := fs.Parse(args); err != nil {
		return err
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	app := cliApp(a)
	app.ToolsExecutions(*runID, *session, *toolName, *callID, *page, *pageSize)
	return nil
}

func artifactCmd(args []string) error {
	if len(args) == 0 || args[0] != "get" {
		return fmt.Errorf("usage: numen artifact get <artifactId>")
	}
	fs := flag.NewFlagSet("artifact get", flag.ContinueOnError)
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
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
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	app := cliApp(a)
	app.ArtifactGet(id)
	return nil
}

func serveCmd(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8787", "listen address")
	baseDir := fs.String("base-dir", ".", "workspace base dir")
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	governancePath := fs.String("governance", "", "governance config json")
	enablement := fs.String("enablement", "", "enablement config file")
	allowOverwrite := fs.Bool("allow-tool-overwrite", false, "allow duplicate tool registration")
	reviewEnabled := fs.Bool("review-enabled", true, "run background review after each run")
	model := fs.String("model", modelName, "model provider (deterministic|openai)")
	modelConfig := fs.String("model-config", "", "model config file for openai")
	semanticConfig := fs.String("semantic-config", "", "semantic service config file")
	reviewConfig := fs.String("review-config", "", "review config file")
	mcpConfig := fs.String("mcp-config", "", "mcp config json")
	webuiConfig := fs.String("webui-config", "", "webui token config json")
	reportsDir := fs.String("reports-dir", "reports", "evaluation reports directory")
	maxRead := fs.Int64("max-read-bytes", sandbox.DefaultMaxBytes, "max read bytes")
	maxWrite := fs.Int64("max-write-bytes", sandbox.DefaultMaxBytes, "max write bytes")
	maxAttachment := fs.Int64("max-attachment-bytes", sandbox.DefaultMaxBytes, "max attachment bytes")
	encodings := fs.String("allowed-encodings", sandbox.DefaultEncoding, "allowed encodings (comma separated)")
	formats := fs.String("write-formats", strings.Join(sandbox.DefaultWriteFormats, ","), "allowed write formats")
	documentFormats := fs.String("document-formats", strings.Join(sandbox.DefaultDocumentFormats, ","), "allowed document formats (comma separated)")
	attachmentMimes := fs.String("attachment-mimes", strings.Join(sandbox.DefaultAttachmentMimes, ","), "allowed attachment mimes (comma separated)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	policy := sandbox.DefaultPolicy(*baseDir)
	policy.MaxReadBytes = *maxRead
	policy.MaxWriteBytes = *maxWrite
	policy.MaxAttachmentBytes = *maxAttachment
	policy.AllowedEncodings = splitList(*encodings)
	policy.AllowedWriteFormats = splitList(*formats)
	policy.AllowedDocumentFormats = splitList(*documentFormats)
	policy.AllowedAttachmentMimes = splitList(*attachmentMimes)
	if err := policy.Validate(); err != nil {
		return err
	}
	cfg := defaultAppConfig(*storeMode, *dataDir, policy, *dbURL)
	cfg.EnablementFile = *enablement
	cfg.AllowOverwrite = *allowOverwrite
	cfg.ReviewEnabled = *reviewEnabled
	cfg.Model = *model
	cfg.ModelConfigPath = *modelConfig
	cfg.SemanticConfigPath = *semanticConfig
	cfg.ReviewConfigPath = *reviewConfig
	cfg.WebUIConfigPath = *webuiConfig
	cfg.ReportsDir = *reportsDir
	if err := applyMcpConfig(&cfg, *mcpConfig); err != nil {
		return err
	}
	if *governancePath != "" {
		gc, lerr := loadGovernanceConfig(*governancePath, *baseDir)
		if lerr != nil {
			return lerr
		}
		gc.Sandbox = policy
		if err := gc.Validate(); err != nil {
			return err
		}
		cfg.Governance = gc
	}
	a, err := buildApp(cfg)
	if err != nil {
		return err
	}
	if a.stores.Mode == "shared" {
		if err := a.svc.Recover(); err != nil {
			return err
		}
	}
	if err := a.runtime.Recover(); err != nil {
		return err
	}
	srv := httpapi.New(*addr, &httpapi.App{
		Runs:            a.svc,
		Traces:          a.stores.Traces,
		Approvals:       a.stores.Approvals,
		Executions:      a.executions,
		Artifacts:       a.artifacts,
		Registry:        a.registry,
		Enablement:      a.enablement,
		Mode:            a.stores.Mode,
		Version:         a.version,
		Model:           a.model,
		Policy:          policy,
		Sessions:        a.sessions,
		Checkpoints:     a.checkpoints,
		Memories:        a.memories,
		HybridSearch:    a.hybridSearch,
		MemoryWriter:    a.memoryWriter,
		Skills:          a.skillsStore,
		Reviews:         a.reviews,
		Applier:         a.applier,
		PromptBuilder:   a.promptBuilder,
		Compressor:      a.compressor,
		ModelClient:     a.modelClient,
		Personas:        a.personas,
		Runtime:         a.runtime,
		ReviewScheduler: a.scheduler,
		WebUI:           a.webuiTokens,
		IMBindings:      a.imBindings,
		IMMessages:      a.imMessages,
		ReportsDir:      a.reportsDir,
		Governance:      a.governance,
	})
	fmt.Printf("numen serving on %s (store=%s, baseDir=%s)\n", *addr, a.stores.Mode, policy.BaseDir)
	return srv.ListenAndServe()
}

func rolesCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("roles subcommand required: import|list|show|enable|disable")
	}
	fs := flag.NewFlagSet("roles", flag.ContinueOnError)
	user := fs.String("user", "", "user id")
	role := fs.String("role", "", "role id")
	file := fs.String("file", "", "role card json file")
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	flags, _ := splitArgs(args[1:])
	if err := fs.Parse(flags); err != nil {
		return err
	}
	if *user == "" {
		return fmt.Errorf("--user required")
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	app := cliApp(a)
	switch args[0] {
	case "import":
		if *file == "" {
			return fmt.Errorf("--file required for import")
		}
		app.RolesImport(*user, *file)
	case "list":
		app.RolesList(*user)
	case "show":
		if *role == "" {
			return fmt.Errorf("--role required for show")
		}
		app.RolesShow(*user, *role)
	case "enable":
		if *role == "" {
			return fmt.Errorf("--role required for enable")
		}
		app.RolesSetEnabled(*user, *role, true)
	case "disable":
		if *role == "" {
			return fmt.Errorf("--role required for disable")
		}
		app.RolesSetEnabled(*user, *role, false)
	default:
		return fmt.Errorf("unknown roles subcommand %q", args[0])
	}
	return nil
}

func stylesCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("styles subcommand required: import|list|show|enable|disable")
	}
	fs := flag.NewFlagSet("styles", flag.ContinueOnError)
	user := fs.String("user", "", "user id")
	style := fs.String("style", "", "style id")
	file := fs.String("file", "", "style json file")
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	flags, _ := splitArgs(args[1:])
	if err := fs.Parse(flags); err != nil {
		return err
	}
	if *user == "" {
		return fmt.Errorf("--user required")
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	app := cliApp(a)
	switch args[0] {
	case "import":
		if *file == "" {
			return fmt.Errorf("--file required for import")
		}
		app.StylesImport(*user, *file)
	case "list":
		app.StylesList(*user)
	case "show":
		if *style == "" {
			return fmt.Errorf("--style required for show")
		}
		app.StylesShow(*user, *style)
	case "enable":
		if *style == "" {
			return fmt.Errorf("--style required for enable")
		}
		app.StylesSetEnabled(*user, *style, true)
	case "disable":
		if *style == "" {
			return fmt.Errorf("--style required for disable")
		}
		app.StylesSetEnabled(*user, *style, false)
	default:
		return fmt.Errorf("unknown styles subcommand %q", args[0])
	}
	return nil
}

func sessionsCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("sessions subcommand required: show|messages|list")
	}
	switch args[0] {
	case "show":
		fs := flag.NewFlagSet("sessions show", flag.ContinueOnError)
		storeMode := fs.String("store", "file", "memory|file|shared")
		dbURL := addDBURLFlag(fs)
		dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
		flags, pos := splitArgs(args[1:])
		if err := fs.Parse(flags); err != nil {
			return err
		}
		if len(pos) == 0 {
			return fmt.Errorf("sessionId required")
		}
		a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
		if err != nil {
			return err
		}
		cliApp(a).SessionShow(pos[0])
		return nil
	case "messages":
		fs := flag.NewFlagSet("sessions messages", flag.ContinueOnError)
		storeMode := fs.String("store", "file", "memory|file|shared")
		dbURL := addDBURLFlag(fs)
		dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
		limit := fs.Int("limit", 0, "message limit")
		flags, pos := splitArgs(args[1:])
		if err := fs.Parse(flags); err != nil {
			return err
		}
		if len(pos) == 0 {
			return fmt.Errorf("sessionId required")
		}
		a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
		if err != nil {
			return err
		}
		cliApp(a).SessionMessages(pos[0], *limit)
		return nil
	case "list":
		fs := flag.NewFlagSet("sessions list", flag.ContinueOnError)
		user := fs.String("user", "", "user id")
		storeMode := fs.String("store", "file", "memory|file|shared")
		dbURL := addDBURLFlag(fs)
		dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *user == "" {
			return fmt.Errorf("--user required")
		}
		a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
		if err != nil {
			return err
		}
		cliApp(a).SessionList(*user)
		return nil
	default:
		return fmt.Errorf("unknown sessions subcommand %q", args[0])
	}
}

func contextCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("context subcommand required: build|compress|checkpoints|checkpoint")
	}
	switch args[0] {
	case "build":
		fs := flag.NewFlagSet("context build", flag.ContinueOnError)
		session := fs.String("session", "", "session id")
		user := fs.String("user", "", "user id (defaults to session owner)")
		role := fs.String("role", "default", "role id")
		instructions := fs.String("instructions", "", "temporary instructions")
		storeMode := fs.String("store", "file", "memory|file|shared")
		dbURL := addDBURLFlag(fs)
		dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *session == "" {
			return fmt.Errorf("--session required")
		}
		a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
		if err != nil {
			return err
		}
		cliApp(a).ContextBuildWithRole(*session, *user, *role, *instructions)
		return nil
	case "compress":
		fs := flag.NewFlagSet("context compress", flag.ContinueOnError)
		session := fs.String("session", "", "session id")
		tokens := fs.Int("input-tokens", 100000, "input token usage")
		storeMode := fs.String("store", "file", "memory|file|shared")
		dbURL := addDBURLFlag(fs)
		dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
		model := fs.String("model", modelName, "model provider (deterministic|openai)")
		modelConfig := fs.String("model-config", "", "model config file for openai")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *session == "" {
			return fmt.Errorf("--session required")
		}
		cfg := defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL)
		cfg.Model = *model
		cfg.ModelConfigPath = *modelConfig
		a, err := buildApp(cfg)
		if err != nil {
			return err
		}
		cliApp(a).ContextCompress(*session, *tokens)
		return nil
	case "checkpoints":
		fs := flag.NewFlagSet("context checkpoints", flag.ContinueOnError)
		session := fs.String("session", "", "session id")
		storeMode := fs.String("store", "file", "memory|file|shared")
		dbURL := addDBURLFlag(fs)
		dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *session == "" {
			return fmt.Errorf("--session required")
		}
		a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
		if err != nil {
			return err
		}
		cliApp(a).ContextCheckpoints(*session)
		return nil
	case "checkpoint":
		fs := flag.NewFlagSet("context checkpoint", flag.ContinueOnError)
		storeMode := fs.String("store", "file", "memory|file|shared")
		dbURL := addDBURLFlag(fs)
		dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
		flags, pos := splitArgs(args[1:])
		if err := fs.Parse(flags); err != nil {
			return err
		}
		if len(pos) == 0 {
			return fmt.Errorf("checkpointId required")
		}
		a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
		if err != nil {
			return err
		}
		cliApp(a).ContextCheckpointGet(pos[0])
		return nil
	default:
		return fmt.Errorf("unknown context subcommand %q", args[0])
	}
}

func memoryCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("memory subcommand required: write|read|archive|search")
	}
	fs := flag.NewFlagSet("memory", flag.ContinueOnError)
	user := fs.String("user", "", "user id")
	role := fs.String("role", "default", "role id")
	category := fs.String("category", "", "memory category")
	content := fs.String("content", "", "memory content")
	query := fs.String("query", "", "search query")
	limit := fs.Int("limit", 0, "search limit")
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	semanticConfig := fs.String("semantic-config", "", "semantic service config file")
	flags, pos := splitArgs(args[1:])
	if err := fs.Parse(flags); err != nil {
		return err
	}
	cfg := defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL)
	cfg.SemanticConfigPath = *semanticConfig
	a, err := buildApp(cfg)
	if err != nil {
		return err
	}
	app := cliApp(a)
	switch args[0] {
	case "write":
		if *user == "" || *category == "" || *content == "" {
			return fmt.Errorf("--user, --category, and --content required")
		}
		app.MemoryWrite(*user, *role, *category, *content)
	case "read":
		if *user == "" || len(pos) == 0 {
			return fmt.Errorf("--user and memoryId required")
		}
		app.MemoryRead(*user, *role, *category, pos[0])
	case "archive":
		if *user == "" || len(pos) == 0 {
			return fmt.Errorf("--user and memoryId required")
		}
		app.MemoryArchive(*user, pos[0])
	case "search":
		if *user == "" || *role == "" {
			return fmt.Errorf("--user and --role required")
		}
		app.MemorySearch(*user, *role, *query, *category, *limit)
	default:
		return fmt.Errorf("unknown memory subcommand %q", args[0])
	}
	return nil
}

func skillsCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("skills subcommand required: index|view|stats|similar|enable|patch|archive|pin|unpin")
	}
	fs := flag.NewFlagSet("skills", flag.ContinueOnError)
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	semanticConfig := fs.String("semantic-config", "", "semantic service config file")
	sourceTrace := fs.String("source-trace", "", "source trace id for lifecycle operation")
	user := fs.String("user", "", "user id for lifecycle operation")
	session := fs.String("session", "", "session id for lifecycle operation")
	role := fs.String("role", "", "role id for lifecycle operation")
	threshold := fs.Float64("threshold", 0.75, "similarity threshold")
	body := fs.String("body", "", "skill body for patch")
	bodyFile := fs.String("body-file", "", "skill body file for patch")
	flags, pos := splitArgs(args[1:])
	if err := fs.Parse(flags); err != nil {
		return err
	}
	cfg := defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL)
	cfg.SemanticConfigPath = *semanticConfig
	a, err := buildApp(cfg)
	if err != nil {
		return err
	}
	app := cliApp(a)
	requireLifecycleFlags := func() error {
		if len(pos) == 0 {
			return fmt.Errorf("skillId required")
		}
		if *sourceTrace == "" {
			return fmt.Errorf("--source-trace required")
		}
		if *user == "" || *session == "" || *role == "" {
			return fmt.Errorf("--user, --session, and --role required")
		}
		return nil
	}
	switch args[0] {
	case "index":
		app.SkillsIndex()
	case "view":
		if len(pos) == 0 {
			return fmt.Errorf("skillId required")
		}
		app.SkillView(pos[0])
	case "stats":
		skillID := ""
		if len(pos) > 0 {
			skillID = pos[0]
		}
		app.SkillStats(skillID)
	case "similar":
		app.SkillSimilar(*threshold)
	case "enable":
		if err := requireLifecycleFlags(); err != nil {
			return err
		}
		app.SkillEnable(pos[0], *sourceTrace, *user, *session, *role)
	case "patch":
		if err := requireLifecycleFlags(); err != nil {
			return err
		}
		patchBody := *body
		if *bodyFile != "" {
			data, rerr := os.ReadFile(*bodyFile)
			if rerr != nil {
				return rerr
			}
			patchBody = string(data)
		}
		if patchBody == "" {
			return fmt.Errorf("--body or --body-file required for patch")
		}
		app.SkillPatch(pos[0], *sourceTrace, *user, *session, *role, patchBody)
	case "archive":
		if err := requireLifecycleFlags(); err != nil {
			return err
		}
		app.SkillArchive(pos[0], *sourceTrace, *user, *session, *role)
	case "pin":
		if err := requireLifecycleFlags(); err != nil {
			return err
		}
		app.SkillPin(pos[0], *sourceTrace, *user, *session, *role)
	case "unpin":
		if err := requireLifecycleFlags(); err != nil {
			return err
		}
		app.SkillUnpin(pos[0], *sourceTrace, *user, *session, *role)
	default:
		return fmt.Errorf("unknown skills subcommand %q", args[0])
	}
	return nil
}

func reviewsCmd(args []string) error {
	if len(args) < 1 || args[0] != "list" {
		return fmt.Errorf("usage: numen reviews list --run <runId>")
	}
	fs := flag.NewFlagSet("reviews list", flag.ContinueOnError)
	runID := fs.String("run", "", "run id")
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *runID == "" {
		return fmt.Errorf("--run required")
	}
	a, err := buildApp(defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL))
	if err != nil {
		return err
	}
	cliApp(a).ReviewsList(*runID)
	return nil
}

func cliApp(a *app) *cli.App {
	return &cli.App{
		Runs: a.svc, Traces: a.stores.Traces, Approvals: a.stores.Approvals,
		Executions: a.executions, Artifacts: a.artifacts, Registry: a.registry,
		Enablement: a.enablement, Mode: a.stores.Mode,
		Sessions: a.sessions, Checkpoints: a.checkpoints, Memories: a.memories, HybridSearch: a.hybridSearch,
		MemoryWriter: a.memoryWriter, Skills: a.skillsStore, Reviews: a.reviews,
		PromptBuilder: a.promptBuilder, Compressor: a.compressor, ModelClient: a.modelClient,
		Personas: a.personas,
		Runtime:  a.runtime,
		Applier:  a.applier,
	}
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

func addDBURLFlag(fs *flag.FlagSet) *string {
	return fs.String("db-url", "", "postgres DSN for shared store")
}

func loadGovernanceConfig(path, baseDir string) (governance.GovernanceConfig, error) {
	return adaptergovernance.Load(path, baseDir)
}

func applyMcpConfig(cfg *appConfig, path string) error {
	if path == "" {
		return nil
	}
	mcfg, err := adaptermcp.Load(path)
	if err != nil {
		return err
	}
	cfg.McpServers = mcfg.Servers
	return nil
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
