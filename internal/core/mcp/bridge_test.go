package mcp_test

import (
	"testing"

	"numen/internal/core/mcp"
	"numen/internal/core/tool"
)

func TestServerConfigValidation(t *testing.T) {
	valid := mcp.ServerConfig{
		ServerID:      "demo",
		Enabled:       false,
		TransportType: mcp.TransportStdio,
		Prefix:        "mcp_demo_",
		ToolRiskLevel: tool.RiskMedium,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	bad := valid
	bad.TransportType = "tcp"
	if err := bad.Validate(); err == nil {
		t.Fatal("invalid transport accepted")
	}
	bad2 := valid
	bad2.ToolRiskLevel = "none"
	if err := bad2.Validate(); err == nil {
		t.Fatal("invalid risk accepted")
	}
}
