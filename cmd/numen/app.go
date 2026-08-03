package main

import (
	"fmt"
	"path/filepath"
	"time"

	artifactfile "numen/internal/adapter/artifact/file"
	artifactmemory "numen/internal/adapter/artifact/memory"
	adaptermcp "numen/internal/adapter/mcp"
	"numen/internal/adapter/store"
	"numen/internal/adapter/tool/builtin"
	"numen/internal/adapter/tool/dispatcher"
	enablementtool "numen/internal/adapter/tool/enablement"
	filetool "numen/internal/adapter/tool/file"
	memorytool "numen/internal/adapter/tool/memory"
	skillstool "numen/internal/adapter/tool/skills"
	webtool "numen/internal/adapter/tool/web"
	"numen/internal/core/artifact"
	coremcp "numen/internal/core/mcp"
	"numen/internal/core/permission"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

type appConfig struct {
	StoreMode         string
	DataDir           string
	Policy            sandbox.Policy
	EnablementFile    string
	AllowOverwrite    bool
	MemoryFile        string
	SkillsRoot        string
	SkillsRegistry    string
	McpServers        []coremcp.ServerConfig
	McpDescriptors    []coremcp.ToolDescriptor
	McpHandlerFactory func(tool.Definition) tool.Tool
}

type app struct {
	svc         *run.Service
	stores      *store.Stores
	policy      sandbox.Policy
	registry    *tool.Registry
	executions  tool.ToolExecutionStore
	artifacts   artifact.Store
	enablement  *tool.Enablement
	memoryStore *memorytool.Store
	skills      *skillstool.Manager
}

func defaultAppConfig(mode, dataDir string, policy sandbox.Policy) appConfig {
	return appConfig{
		StoreMode:      mode,
		DataDir:        dataDir,
		Policy:         policy,
		MemoryFile:     filepath.Join(dataDir, "memory.json"),
		SkillsRoot:     filepath.Join(dataDir, "skills"),
		SkillsRegistry: filepath.Join(dataDir, "skills-registry.json"),
	}
}

func buildApp(cfg appConfig) (*app, error) {
	st, err := store.New(cfg.StoreMode, cfg.DataDir)
	if err != nil {
		return nil, err
	}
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
		&memorytool.MemoryWriteToolHandler{Store: mem},
		&memorytool.MemoryRecallToolHandler{Store: mem},
		&skillstool.SkillsListToolHandler{Manager: skills},
		&skillstool.SkillViewToolHandler{Manager: skills},
		&skillstool.SkillManageToolHandler{Manager: skills},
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
		if cfg.McpHandlerFactory == nil {
			return nil, fmt.Errorf("MCP transport not implemented this phase; handler factory required to register tools")
		}
		for _, server := range cfg.McpServers {
			if !server.Enabled {
				continue
			}
			if err := server.Validate(); err != nil {
				return nil, fmt.Errorf("invalid MCP server %q: %w", server.ServerID, err)
			}
			if err := adaptermcp.Register(reg, server, cfg.McpDescriptors, cfg.McpHandlerFactory); err != nil {
				return nil, err
			}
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

	d := dispatcher.New(reg, st.Approvals, st.Traces)
	d.Executions = st.Executions
	d.Artifacts = artifacts
	d.Permissions = permission.NewDefault()
	d.Enablement = enablement
	d.PollInterval = 25 * time.Millisecond

	svc := run.NewService(st.Runs, st.Traces, st.Approvals, d)
	return &app{
		svc:         svc,
		stores:      st,
		policy:      cfg.Policy,
		registry:    reg,
		executions:  st.Executions,
		artifacts:   artifacts,
		enablement:  enablement,
		memoryStore: mem,
		skills:      skills,
	}, nil
}
