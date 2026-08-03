package main

import (
	"numen/internal/adapter/store"
	"numen/internal/adapter/tool/dispatcher"
	filetool "numen/internal/adapter/tool/file"
	"numen/internal/core/run"
	"numen/internal/core/sandbox"
	"numen/internal/core/tool"
)

type app struct {
	svc      *run.Service
	stores   *store.Stores
	policy   sandbox.Policy
	registry *tool.Registry
}

func buildApp(storeMode, dataDir string, policy sandbox.Policy) (*app, error) {
	st, err := store.New(storeMode, dataDir)
	if err != nil {
		return nil, err
	}
	reg := tool.NewRegistry()
	for _, t := range []tool.Tool{
		&filetool.FileReadToolHandler{Policy: policy, Traces: st.Traces},
		&filetool.FileWriteToolHandler{Policy: policy, Traces: st.Traces},
		&filetool.DocumentWriteToolHandler{Policy: policy, Traces: st.Traces},
	} {
		if err := reg.Register(t); err != nil {
			return nil, err
		}
	}
	d := dispatcher.New(reg, st.Approvals, st.Traces)
	svc := run.NewService(st.Runs, st.Traces, st.Approvals, d)
	return &app{svc: svc, stores: st, policy: policy, registry: reg}, nil
}
