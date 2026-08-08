package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	artifactfile "numen/internal/adapter/artifact/file"
	artifactmemory "numen/internal/adapter/artifact/memory"
	defaultcompress "numen/internal/adapter/compression/default"
	imlocal "numen/internal/adapter/im/local"
	adaptermcp "numen/internal/adapter/mcp"
	stdio "numen/internal/adapter/mcp/stdio"
	dedupeadapter "numen/internal/adapter/memory/dedupe"
	memoryfile "numen/internal/adapter/memory/file"
	fusionadapter "numen/internal/adapter/memory/fusion"
	memmemory "numen/internal/adapter/memory/memory"
	mempolicy "numen/internal/adapter/memory/policy"
	memwriter "numen/internal/adapter/memory/writer"
	deterministicmodel "numen/internal/adapter/model/deterministic"
	openaimodel "numen/internal/adapter/model/openai"
	personafile "numen/internal/adapter/persona/file"
	personamemory "numen/internal/adapter/persona/memory"
	defaultprompt "numen/internal/adapter/prompt/default"
	semanticindex "numen/internal/adapter/semantic/index"
	semanticopenai "numen/internal/adapter/semantic/openai"
	sessionadapter "numen/internal/adapter/session"
	sessionfile "numen/internal/adapter/session/file"
	sessionmemory "numen/internal/adapter/session/memory"
	reviewadapter "numen/internal/adapter/skill/review"
	"numen/internal/adapter/store"
	storepostgres "numen/internal/adapter/store/postgres"
	"numen/internal/adapter/tool/builtin"
	"numen/internal/adapter/tool/dispatcher"
	enablementtool "numen/internal/adapter/tool/enablement"
	filetool "numen/internal/adapter/tool/file"
	filecodec "numen/internal/adapter/tool/file/codec"
	memorytool "numen/internal/adapter/tool/memory"
	skillstool "numen/internal/adapter/tool/skills"
	webtool "numen/internal/adapter/tool/web"
	adapterwebui "numen/internal/adapter/webui"
	"numen/internal/core/agent"
	"numen/internal/core/artifact"
	corectx "numen/internal/core/context"
	"numen/internal/core/governance"
	coreim "numen/internal/core/im"
	coremcp "numen/internal/core/mcp"
	"numen/internal/core/memory"
	"numen/internal/core/permission"
	"numen/internal/core/persona"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/skill"
	"numen/internal/core/tool"
	corewebui "numen/internal/core/webui"
)

type appConfig struct {
	StoreMode          string
	DataDir            string
	DBURL              string
	Policy             sandbox.Policy
	Governance         governance.GovernanceConfig
	EnablementFile     string
	AllowOverwrite     bool
	MemoryFile         string
	SkillsRoot         string
	SkillsRegistry     string
	ReviewEnabled      bool
	ReviewConfigPath   string
	Version            string
	Model              string
	ModelConfigPath    string
	SemanticConfigPath string
	McpServers         []coremcp.ServerConfig
	WebUIConfigPath    string
	ReportsDir         string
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
	sessions      corectx.SessionStore
	checkpoints   corectx.ContextCheckpointStore
	memories      memory.MemoryStore
	hybridSearch  memory.HybridSearch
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
	mcpClosers    []io.Closer
	webuiTokens   corewebui.TokenStore
	imBindings    coreim.BindingStore
	imMessages    coreim.MessageStore
	governance    governance.GovernanceConfig
	reportsDir    string
	version       string
	model         string
}

func defaultAppConfig(mode, dataDir string, policy sandbox.Policy, dbURLs ...string) appConfig {
	gc := governance.DefaultConfig(dataDir)
	gc.Sandbox = policy
	dbURL := os.Getenv("NUMEN_DB_URL")
	if len(dbURLs) > 0 && dbURLs[0] != "" {
		dbURL = dbURLs[0]
	}
	return appConfig{
		StoreMode:      mode,
		DataDir:        dataDir,
		DBURL:          dbURL,
		Policy:         policy,
		Governance:     gc,
		MemoryFile:     filepath.Join(dataDir, "memory.json"),
		SkillsRoot:     filepath.Join(dataDir, "skills"),
		SkillsRegistry: filepath.Join(dataDir, "skills-registry.json"),
		ReviewEnabled:  true,
		Version:        version,
		Model:          modelName,
		ReportsDir:     "reports",
	}
}

func buildApp(cfg appConfig) (*app, error) {
	st, err := store.New(cfg.StoreMode, cfg.DataDir, store.WithDBURL(cfg.DBURL))
	if err != nil {
		return nil, err
	}
	shared := cfg.StoreMode == "shared"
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
	var skillsStore skill.SkillStore
	var legacySkills *skillstool.Manager
	if shared {
		skillsStore = storepostgres.NewSkillStore(st.Pool, st.Traces)
	} else {
		mgr := &skillstool.Manager{Root: cfg.SkillsRoot, RegistryPath: cfg.SkillsRegistry}
		mgr.Traces = st.Traces
		mgr.Now = time.Now
		skillsStore = mgr
		legacySkills = mgr
	}
	var reviews skill.ReviewStore
	if shared {
		reviews = storepostgres.NewReviewStore(st.Pool)
	} else if cfg.StoreMode == "file" {
		reviews = reviewadapter.NewFileReviewStore(cfg.DataDir)
	} else {
		reviews = reviewadapter.NewMemoryReviewStore()
	}
	promptBuilder := defaultprompt.New()
	compressor := defaultcompress.New()
	reviewCfg, err := reviewadapter.LoadReviewConfig(cfg.ReviewConfigPath)
	if err != nil {
		return nil, err
	}
	modelClient, err := newModelClient(cfg.Model, cfg.ModelConfigPath)
	if err != nil {
		return nil, err
	}

	var sessions corectx.SessionStore
	var checkpoints corectx.ContextCheckpointStore
	var memories memory.MemoryStore
	if shared {
		sessions = storepostgres.NewSessionStore(st.Pool)
		checkpoints = defaultcompress.NewMemoryCheckpointStore()
		memories = storepostgres.NewMemoryStore(st.Pool, st.Traces)
	} else if cfg.StoreMode == "file" {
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
	var embedder memory.EmbeddingProvider
	var reranker memory.RerankProvider
	var semanticIdx memory.SemanticIndexStore
	var semanticCfg memory.SemanticConfig
	if cfg.SemanticConfigPath != "" {
		sc, lerr := loadSemanticConfig(cfg.SemanticConfigPath)
		if lerr != nil {
			_ = st.Traces.Append(run.Trace{
				TraceID: run.NewTraceID(), Kind: "memory", Action: "semantic_config_invalid",
				Detail: map[string]any{"error": lerr.Error()}, Timestamp: time.Now(),
			})
		} else if client, cerr := semanticopenai.NewClient(sc); cerr != nil {
			_ = st.Traces.Append(run.Trace{
				TraceID: run.NewTraceID(), Kind: "memory", Action: "semantic_config_invalid",
				Detail: map[string]any{"error": cerr.Error()}, Timestamp: time.Now(),
			})
		} else {
			embedder = client
			reranker = client
			semanticCfg = sc
			if ss, ok := skillsStore.(*storepostgres.SkillStore); ok {
				ss.Embedder = client
			}
			if mgr, ok := skillsStore.(*skillstool.Manager); ok {
				mgr.Embedder = client
			}
			if shared {
				idx := storepostgres.NewSemanticIndexStore(st.Pool)
				idx.Embedder = client
				semanticIdx = idx
			} else if cfg.StoreMode == "file" {
				idx := semanticindex.New(cfg.DataDir)
				idx.Embedder = client
				semanticIdx = idx
			} else {
				idx := semanticindex.NewMemory()
				idx.Embedder = client
				semanticIdx = idx
			}
			memories = &dedupeadapter.Store{
				Store: memories, Embedder: client, Index: semanticIdx,
				Traces: st.Traces, NearThreshold: sc.NearThreshold,
			}
		}
	}

	memPolicy := memory.NewMapMemoryWritePolicy()
	for user, cats := range cfg.Governance.MemoryBans {
		for _, cat := range cats {
			memPolicy.BanCategory(user, cat)
		}
	}
	memories = &mempolicy.PolicyStore{Store: memories, Policy: memPolicy, Traces: st.Traces}
	memoryWriter := memwriter.New(memories)
	hybrid := &fusionadapter.Search{
		Keyword: memories, Embedder: embedder, Index: semanticIdx, Reranker: reranker,
		Traces: st.Traces, MinSimilarity: semanticCfg.MinSimilarity,
		CandidateLimit: semanticCfg.CandidateLimit, TopK: semanticCfg.TopK,
		RerankCandidateLimit: semanticCfg.RerankCandidateLimit,
	}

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
		&filetool.DocumentReadToolHandler{Policy: cfg.Policy, Traces: st.Traces, Codecs: filecodec.NewDefault()},
		&filetool.DocumentWriteToolHandler{Policy: cfg.Policy, Traces: st.Traces, Codecs: filecodec.NewDefault()},
		&filetool.DocumentListToolHandler{Policy: cfg.Policy, Traces: st.Traces},
		&webtool.FetchToolHandler{},
		&memorytool.CoreMemoryWriteToolHandler{Store: memories, Traces: st.Traces, RoleID: "default"},
		&memorytool.CoreMemoryRecallToolHandler{Store: memories, Search: hybrid, Traces: st.Traces, RoleID: "default", Legacy: mem},
		&skillstool.CoreSkillsListToolHandler{Store: skillsStore},
		&skillstool.CoreSkillViewToolHandler{Store: skillsStore},
		&skillstool.CoreSkillManageToolHandler{Store: skillsStore, Legacy: legacySkills},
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

	var mcpClosers []io.Closer
	if len(cfg.McpServers) > 0 {
		var err error
		mcpClosers, err = registerMcpServers(context.Background(), reg, st.Traces, cfg.McpServers)
		if err != nil {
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
	applier := reviewadapter.New(memories, skillsStore)
	applier.MemoryPolicy = memPolicy
	applier.SkillPolicy = skillPolicy
	applier.SourceValidator = &skill.SourceTraceValidator{Traces: st.Traces}
	applier.Whitelist = governance.NewWhitelist(cfg.Governance.AutomationWhitelist...)
	applier.Traces = st.Traces
	applier.Source = skill.TrustedExperienceApplier
	scheduler := &reviewadapter.Scheduler{
		Reviews: reviews, Applier: applier, Traces: st.Traces, Client: modelClient,
		Enabled: cfg.ReviewEnabled, RoleID: "default", Policy: &reviewCfg, Sessions: sessions,
	}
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
	webuiTokens, err := adapterwebui.Load(cfg.WebUIConfigPath)
	if err != nil {
		return nil, err
	}
	imDataDir := ""
	if cfg.StoreMode == "file" {
		imDataDir = cfg.DataDir
	}
	imStore := imlocal.New(imDataDir)
	reportsDir := cfg.ReportsDir
	if reportsDir == "" {
		reportsDir = "reports"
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
		sessions:      sessions,
		checkpoints:   checkpoints,
		memories:      memories,
		hybridSearch:  hybrid,
		memoryWriter:  memoryWriter,
		skillsStore:   skillsStore,
		reviews:       reviews,
		promptBuilder: promptBuilder,
		compressor:    compressor,
		modelClient:   modelClient,
		runtime:       rt,
		scheduler:     scheduler,
		applier:       applier,
		personas:      personaService,
		mcpClosers:    mcpClosers,
		webuiTokens:   webuiTokens,
		imBindings:    imStore,
		imMessages:    imStore,
		governance:    cfg.Governance,
		reportsDir:    reportsDir,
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

func loadSemanticConfig(path string) (memory.SemanticConfig, error) {
	if path == "" {
		return memory.SemanticConfig{}, fmt.Errorf("--semantic-config required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return memory.SemanticConfig{}, fmt.Errorf("read semantic config: %w", err)
	}
	var cfg memory.SemanticConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return memory.SemanticConfig{}, fmt.Errorf("parse semantic config: %w", err)
	}
	return cfg.Normalize()
}

func registerMcpServers(ctx context.Context, reg *tool.Registry, traces run.TraceStore, servers []coremcp.ServerConfig) ([]io.Closer, error) {
	var closers []io.Closer
	for _, server := range servers {
		if !server.Enabled {
			continue
		}
		if err := server.Validate(); err != nil {
			return nil, fmt.Errorf("invalid MCP server %q: %w", server.ServerID, err)
		}
		tr, err := stdio.New(server, traces)
		if err != nil {
			return nil, err
		}
		before := len(reg.Names())
		if err := adaptermcp.RegisterFromTransport(ctx, reg, tr, server); err != nil {
			_ = traces.Append(run.Trace{
				TraceID:   run.NewTraceID(),
				Step:      -1,
				EventType: run.EventMcpDiscoveryFailed,
				Payload:   map[string]any{"serverId": server.ServerID, "error": err.Error()},
				Kind:      "mcp",
				Action:    "mcp_discovery_failed",
				Timestamp: time.Now(),
			})
			_ = tr.Close()
			continue
		}
		closers = append(closers, tr)
		_ = traces.Append(run.Trace{
			TraceID:   run.NewTraceID(),
			Step:      -1,
			EventType: run.EventMcpBridgeRegistered,
			Payload:   map[string]any{"serverId": server.ServerID, "toolCount": len(reg.Names()) - before},
			Kind:      "mcp",
			Action:    "mcp_bridge_registered",
			Timestamp: time.Now(),
		})
	}
	return closers, nil
}

func (a *app) Close() error {
	var errs []error
	if a.stores != nil && a.stores.Pool != nil {
		a.stores.Pool.Close()
	}
	for _, closer := range a.mcpClosers {
		if err := closer.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
