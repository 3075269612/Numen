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
		Command:       "python3",
		Prefix:        "mcp_demo_",
		ToolRiskLevel: tool.RiskMedium,
		Timeout:       "10s",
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
	bad3 := valid
	bad3.Command = ""
	if err := bad3.Validate(); err == nil {
		t.Fatal("missing stdio command accepted")
	}
	bad4 := valid
	bad4.Timeout = "bogus"
	if err := bad4.Validate(); err == nil {
		t.Fatal("invalid timeout accepted")
	}
}
