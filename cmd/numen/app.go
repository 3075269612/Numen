package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	artifactfile "numen/internal/adapter/artifact/file"
	artifactmemory "numen/internal/adapter/artifact/memory"
	defaultcompress "numen/internal/adapter/compression/default"
	adaptermcp "numen/internal/adapter/mcp"
	memoryfile "numen/internal/adapter/memory/file"
	memmemory "numen/internal/adapter/memory/memory"
	mempolicy "numen/internal/adapter/memory/policy"
	memwriter "numen/internal/adapter/memory/writer"
	deterministicmodel "numen/internal/adapter/model/deterministic"
	openaimodel "numen/internal/adapter/model/openai"
	personafile "numen/internal/adapter/persona/file"
	personamemory "numen/internal/adapter/persona/memory"
	defaultprompt "numen/internal/adapter/prompt/default"
	sessionadapter "numen/internal/adapter/session"
	sessionfile "numen/internal/adapter/session/file"
	sessionmemory "numen/internal/adapter/session/memory"
	reviewadapter "numen/internal/adapter/skill/review"
	"numen/internal/adapter/store"
	"numen/internal/adapter/tool/builtin"
	"numen/internal/adapter/tool/dispatcher"
	enablementtool "numen/internal/adapter/tool/enablement"
	filetool "numen/internal/adapter/tool/file"
	memorytool "numen/internal/adapter/tool/memory"
	skillstool "numen/internal/adapter/tool/skills"
	webtool "numen/internal/adapter/tool/web"
	"numen/internal/core/agent"
	"numen/internal/core/artifact"
	corectx "numen/internal/core/context"
	"numen/internal/core/governance"
	coremcp "numen/internal/core/mcp"
	"numen/internal/core/memory"
	"numen/internal/core/permission"
	"numen/internal/core/persona"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/skill"
	"numen/internal/core/tool"
)

type appConfig struct {
	StoreMode         string
	DataDir           string
	Policy            sandbox.Policy
	Governance        governance.GovernanceConfig
	EnablementFile    string
	AllowOverwrite    bool
	MemoryFile        string
	SkillsRoot        string
	SkillsRegistry    string
	ReviewEnabled     bool
	Version           string
	Model             string
	ModelConfigPath   string
	McpServers        []coremcp.ServerConfig
	McpDescriptors    []coremcp.ToolDescriptor
	McpHandlerFactory func(tool.Definition) tool.Tool
}

type app struct {
	svc           *run.Service
	stores        *store.Stores
	policy        sandbox.Policy
	registry      *tool.Registry
	executions    tool.ToolExecutionStore
	artifacts     artifact.Store
	enablement    *tool.Enablement
	memoryStore   *memorytool.Store
	skills        *skillstool.Manager
	sessions      corectx.SessionStore
	checkpoints   corectx.ContextCheckpointStore
	memories      memory.MemoryStore
	memoryWriter  memory.SerializedMemoryWriter
	skillsStore   skill.SkillStore
	reviews       skill.ReviewStore
	promptBuilder corectx.PromptBuilder
	compressor    corectx.ContextCompressor
	modelClient   corectx.ModelClient
	runtime       *agent.DefaultRuntime
	scheduler     *reviewadapter.Scheduler
	applier       skill.ExperienceApplier
	personas      *persona.Service
	version       string
	model         string
}

func defaultAppConfig(mode, dataDir string, policy sandbox.Policy) appConfig {
	gc := governance.DefaultConfig(dataDir)
	gc.Sandbox = policy
	return appConfig{
		StoreMode:      mode,
		DataDir:        dataDir,
		Policy:         policy,
		Governance:     gc,
		MemoryFile:     filepath.Join(dataDir, "memory.json"),
		SkillsRoot:     filepath.Join(dataDir, "skills"),
		SkillsRegistry: filepath.Join(dataDir, "skills-registry.json"),
		ReviewEnabled:  true,
		Version:        version,
		Model:          modelName,
	}
}

func buildApp(cfg appConfig) (*app, error) {
	st, err := store.New(cfg.StoreMode, cfg.DataDir)
	if err != nil {
		return nil, err
	}
	_ = st.Traces.Append(run.Trace{
		TraceID: run.NewTraceID(),
		Kind:    "governance",
		Action:  "config_applied",
		Detail: map[string]any{
			"maxRisk":         string(cfg.Governance.MaxRisk),
			"approvalEnabled": cfg.Governance.ApprovalEnabled,
		},
		Timestamp: time.Now(),
	})
	reg := tool.NewRegistry()
	reg.SetAllowOverwrite(cfg.AllowOverwrite)
	reg.OnOverwrite(func(name string) {
		_ = st.Traces.Append(run.Trace{
			TraceID:   run.NewTraceID(),
			Kind:      "registry",
			Action:    "tool_overwrite",
			Detail:    map[string]any{"name": name},
			Timestamp: time.Now(),
		})
	})

	mem := memorytool.NewStore(cfg.MemoryFile)
	skills := &skillstool.Manager{Root: cfg.SkillsRoot, RegistryPath: cfg.SkillsRegistry}
	reviews := reviewadapter.NewMemoryReviewStore()
	promptBuilder := defaultprompt.New()
	compressor := defaultcompress.New()
	modelClient, err := newModelClient(cfg.Model, cfg.ModelConfigPath)
	if err != nil {
		return nil, err
	}

	var sessions corectx.SessionStore
	var checkpoints corectx.ContextCheckpointStore
	var memories memory.MemoryStore
	if cfg.StoreMode == "file" {
		sf, err := sessionfile.New(cfg.DataDir)
		if err != nil {
			return nil, err
		}
		sessions = sf
		cp, err := defaultcompress.NewCheckpointStore(cfg.DataDir)
		if err != nil {
			return nil, err
		}
		checkpoints = cp
		mf, err := memoryfile.New(cfg.DataDir)
		if err != nil {
			return nil, err
		}
		memories = mf
	} else {
		sessions = sessionmemory.New()
		checkpoints = defaultcompress.NewMemoryCheckpointStore()
		memories = memmemory.New()
	}
	memoryWriter := memwriter.New(memories)

	memPolicy := memory.NewMapMemoryWritePolicy()
	for user, cats := range cfg.Governance.MemoryBans {
		for _, cat := range cats {
			memPolicy.BanCategory(user, cat)
		}
	}
	memories = &mempolicy.PolicyStore{Store: memories, Policy: memPolicy, Traces: st.Traces}
	memoryWriter = memwriter.New(memories)

	skillPolicy := skill.NewDefaultSkillWritePolicy()
	if len(cfg.Governance.SkillTrustedSources) > 0 {
		skillPolicy.TrustedSources = cfg.Governance.SkillTrustedSources
	}
	if len(cfg.Governance.SkillSensitiveFields) > 0 {
		skillPolicy.SensitiveFields = cfg.Governance.SkillSensitiveFields
	}

	handlers := []tool.Tool{
		&builtin.CalculatorToolHandler{},
		&builtin.NoteToolHandler{Store: mem},
		&builtin.TodoToolHandler{Store: mem},
		&filetool.FileReadToolHandler{Policy: cfg.Policy, Traces: st.Traces},
		&filetool.FileWriteToolHandler{Policy: cfg.Policy, Traces: st.Traces},
		&filetool.DocumentReadToolHandler{Policy: cfg.Policy, Traces: st.Traces},
		&filetool.DocumentWriteToolHandler{Policy: cfg.Policy, Traces: st.Traces},
		&filetool.DocumentListToolHandler{Policy: cfg.Policy, Traces: st.Traces},
		&webtool.FetchToolHandler{},
		&memorytool.CoreMemoryWriteToolHandler{Store: memories, Traces: st.Traces, RoleID: "default"},
		&memorytool.CoreMemoryRecallToolHandler{Store: memories, Traces: st.Traces, RoleID: "default", Legacy: mem},
		&skillstool.CoreSkillsListToolHandler{Store: skills},
		&skillstool.CoreSkillViewToolHandler{Store: skills},
		&skillstool.CoreSkillManageToolHandler{Store: skills, Legacy: skills},
	}
	for _, h := range handlers {
		if err := reg.Register(h); err != nil {
			return nil, err
		}
	}

	readHandler := &filetool.FileReadToolHandler{Policy: cfg.Policy, Traces: st.Traces}
	writeHandler := &filetool.FileWriteToolHandler{Policy: cfg.Policy, Traces: st.Traces}
	aliasDefs := []struct {
		name string
		def  tool.Definition
	}{
		{
			name: "read_file",
			def:  readHandler.Definition(),
		},
		{
			name: "write_file",
			def:  writeHandler.Definition(),
		},
	}
	for _, a := range aliasDefs {
		var handler tool.Tool = readHandler
		if a.name == "write_file" {
			handler = writeHandler
		}
		def := a.def
		def.Name = a.name
		def.Source = tool.SourceAlias
		if err := reg.RegisterAlias(handler, def); err != nil {
			return nil, err
		}
	}

	enablement, err := enablementtool.Load(cfg.EnablementFile)
	if err != nil {
		return nil, err
	}
	if err := enablementtool.Validate(enablement, reg.Names()); err != nil {
		return nil, err
	}

	if len(cfg.McpServers) > 0 {
		if err := registerMcpServers(reg, st.Traces, cfg.McpServers, cfg.McpDescriptors, cfg.McpHandlerFactory); err != nil {
			return nil, err
		}
	}

	var artifacts artifact.Store
	if cfg.StoreMode == "file" {
		af, err := artifactfile.NewStore(cfg.DataDir)
		if err != nil {
			return nil, err
		}
		artifacts = af
	} else {
		artifacts = artifactmemory.NewStore()
	}

	var personaStore persona.PersonaStore
	if cfg.StoreMode == "file" {
		ps, err := personafile.New(cfg.DataDir)
		if err != nil {
			return nil, err
		}
		personaStore = ps
	} else {
		personaStore = personamemory.New()
	}
	personaService := &persona.Service{Store: personaStore, Traces: st.Traces}

	d := dispatcher.New(reg, st.Approvals, st.Traces)
	d.Executions = st.Executions
	d.Artifacts = artifacts
	perm := permission.NewThreshold(cfg.Governance.MaxRisk, cfg.Governance.ApprovalEnabled)
	perm.PerUserRisk = cfg.Governance.PerUserRisk
	perm.PerSessionRisk = cfg.Governance.PerSessionRisk
	perm.PerRunRisk = cfg.Governance.PerRunRisk
	d.Permissions = perm
	d.Enablement = enablement
	d.PollInterval = 25 * time.Millisecond
	d.ApprovalTimeout = cfg.Governance.ApprovalTimeout.Std()
	d.Approvers = cfg.Governance.Approvers
	d.Audit = &governance.AuditGate{Traces: st.Traces}

	svc := run.NewService(st.Runs, st.Traces, st.Approvals, d)
	applier := reviewadapter.New(memories, skills)
	applier.MemoryPolicy = memPolicy
	applier.SkillPolicy = skillPolicy
	applier.SourceValidator = &skill.SourceTraceValidator{Traces: st.Traces}
	applier.Whitelist = governance.NewWhitelist(cfg.Governance.AutomationWhitelist...)
	applier.Traces = st.Traces
	applier.Source = skill.TrustedExperienceApplier
	scheduler := &reviewadapter.Scheduler{Reviews: reviews, Applier: applier, Traces: st.Traces, Client: modelClient, Enabled: cfg.ReviewEnabled, RoleID: "default"}
	svc.OnRunFinished = func(r run.Run) {
		_ = sessionadapter.CaptureRun(r, sessions)
		scheduler.OnRunFinished(r)
	}
	loop := &agent.ConversationLoop{
		Model:        modelClient,
		Prompt:       promptBuilder,
		Personas:     personaService,
		Dispatcher:   d,
		Tools:        reg,
		Enablement:   enablement,
		Sessions:     sessions,
		Runs:         st.Runs,
		Traces:       st.Traces,
		Executions:   st.Executions,
		Checkpoints:  checkpoints,
		Compressor:   compressor,
		Policy:       corectx.DefaultCompressionPolicy(),
		MemoryWriter: memoryWriter,
	}
	rt := &agent.DefaultRuntime{
		Loop:     loop,
		Runs:     st.Runs,
		Traces:   st.Traces,
		Sessions: sessions,
		OnRunFinished: func(r run.Run) {
			scheduler.OnRunFinished(r)
		},
	}
	return &app{
		svc:           svc,
		stores:        st,
		version:       cfg.Version,
		model:         cfg.Model,
		policy:        cfg.Policy,
		registry:      reg,
		executions:    st.Executions,
		artifacts:     artifacts,
		enablement:    enablement,
		memoryStore:   mem,
		skills:        skills,
		sessions:      sessions,
		checkpoints:   checkpoints,
		memories:      memories,
		memoryWriter:  memoryWriter,
		skillsStore:   skills,
		reviews:       reviews,
		promptBuilder: promptBuilder,
		compressor:    compressor,
		modelClient:   modelClient,
		runtime:       rt,
		scheduler:     scheduler,
		applier:       applier,
		personas:      personaService,
	}, nil
}

func newModelClient(modelName, configPath string) (corectx.ModelClient, error) {
	switch modelName {
	case "", "deterministic", "fake":
		return deterministicmodel.New(), nil
	case "openai":
		cfg, err := loadOpenAIConfig(configPath)
		if err != nil {
			return nil, err
		}
		return openaimodel.NewClient(cfg)
	default:
		return nil, fmt.Errorf("unsupported model %q (want deterministic or openai)", modelName)
	}
}

func loadOpenAIConfig(path string) (openaimodel.Config, error) {
	if path == "" {
		return openaimodel.Config{}, fmt.Errorf("--model-config required when --model openai")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return openaimodel.Config{}, fmt.Errorf("read model config: %w", err)
	}
	var cfg openaimodel.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return openaimodel.Config{}, fmt.Errorf("parse model config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return openaimodel.Config{}, err
	}
	return cfg, nil
}

func registerMcpServers(reg *tool.Registry, traces run.TraceStore, servers []coremcp.ServerConfig, descriptors []coremcp.ToolDescriptor, newHandler func(tool.Definition) tool.Tool) error {
	if newHandler == nil {
		for _, server := range servers {
			if !server.Enabled {
				continue
			}
			_ = traces.Append(run.Trace{
				TraceID:   run.NewTraceID(),
				Step:      -1,
				EventType: run.EventMcpBridgeRegistrationFail,
				Payload:   map[string]any{"serverId": server.ServerID, "error": "MCP handler factory required"},
				Kind:      "mcp",
				Action:    "mcp_bridge_registration_failed",
				Timestamp: time.Now(),
			})
		}
		return fmt.Errorf("MCP transport not implemented this phase; handler factory required to register tools")
	}
	for _, server := range servers {
		if !server.Enabled {
			continue
		}
		if err := server.Validate(); err != nil {
			return fmt.Errorf("invalid MCP server %q: %w", server.ServerID, err)
		}
		if err := adaptermcp.Register(reg, server, descriptors, newHandler); err != nil {
			_ = traces.Append(run.Trace{
				TraceID:   run.NewTraceID(),
				Step:      -1,
				EventType: run.EventMcpBridgeRegistrationFail,
				Payload:   map[string]any{"serverId": server.ServerID, "error": err.Error()},
				Kind:      "mcp",
				Action:    "mcp_bridge_registration_failed",
				Timestamp: time.Now(),
			})
			return err
		}
		_ = traces.Append(run.Trace{
			TraceID:   run.NewTraceID(),
			Step:      -1,
			EventType: run.EventMcpBridgeRegistered,
			Payload:   map[string]any{"serverId": server.ServerID, "toolCount": len(descriptors)},
			Kind:      "mcp",
			Action:    "mcp_bridge_registered",
			Timestamp: time.Now(),
		})
	}
	return nil
}
