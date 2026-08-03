package tool_test

import (
	"context"
	"testing"

	"numen/internal/core/tool"
)

type defTool struct {
	def tool.Definition
}

func (t defTool) Name() string                { return t.def.Name }
func (t defTool) Risk() tool.RiskLevel        { return t.def.RiskLevel }
func (t defTool) Definition() tool.Definition { return t.def }
func (t defTool) Run(context.Context, map[string]any) tool.Result {
	return tool.Success(map[string]any{"ok": true})
}

func baseDef(name string, risk tool.RiskLevel) tool.Definition {
	return tool.Definition{
		Name:        name,
		Description: "test tool",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		RiskLevel:   risk,
	}
}

func TestRegistryRejectsDuplicateByNameDefault(t *testing.T) {
	reg := tool.NewRegistry()
	if err := reg.Register(defTool{def: baseDef("echo", tool.RiskLow)}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(defTool{def: baseDef("echo", tool.RiskLow)}); err == nil {
		t.Fatal("duplicate registration should fail by default")
	}
}

func TestRegistryAllowOverwriteFiresAudit(t *testing.T) {
	reg := tool.NewRegistry()
	reg.SetAllowOverwrite(true)
	var audited []string
	reg.OnOverwrite(func(name string) { audited = append(audited, name) })
	if err := reg.Register(defTool{def: baseDef("echo", tool.RiskLow)}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(defTool{def: baseDef("echo", tool.RiskLow)}); err != nil {
		t.Fatalf("overwrite should be allowed: %v", err)
	}
	if len(audited) != 1 || audited[0] != "echo" {
		t.Fatalf("overwrite audit missing: %+v", audited)
	}
}

func TestRegistryRejectsInvalidDefinition(t *testing.T) {
	reg := tool.NewRegistry()
	def := baseDef("bad-name!", tool.RiskLow)
	if err := reg.Register(defTool{def: def}); err == nil {
		t.Fatal("invalid name accepted")
	}
}

func TestRegistryListDefinitionsExcludesAliasesWhenNotRegistered(t *testing.T) {
	reg := tool.NewRegistry()
	_ = reg.Register(defTool{def: baseDef("calculator", tool.RiskLow)})
	_ = reg.Register(defTool{def: baseDef("file_read", tool.RiskLow)})
	_ = reg.RegisterAlias(defTool{def: baseDef("file_read", tool.RiskLow)}, baseDef("read_file", tool.RiskLow))
	defs := reg.ListDefinitions()
	if len(defs) != 3 {
		t.Fatalf("unexpected definitions: %+v", defs)
	}
	visible := tool.ListAvailable(defs, "", "", "", nil, nil)
	if len(visible) != 2 || visible[0].Name != "calculator" || visible[1].Name != "file_read" {
		t.Fatalf("aliases should not be model-visible: %+v", visible)
	}
}
