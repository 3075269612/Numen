package governance

import (
	"testing"

	"numen/internal/core/sandbox"
)

func TestDefaultConfigValid(t *testing.T) {
	c := DefaultConfig(t.TempDir())
	if err := c.Validate(); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
}

func TestConfigRejectsEmptyApprovers(t *testing.T) {
	c := DefaultConfig(t.TempDir())
	c.ApprovalEnabled = true
	c.Approvers = nil
	if err := c.Validate(); err == nil {
		t.Fatal("empty approvers accepted")
	}
}

func TestConfigRejectsBadSandbox(t *testing.T) {
	c := DefaultConfig(t.TempDir())
	c.Sandbox = sandbox.Policy{}
	if err := c.Validate(); err == nil {
		t.Fatal("invalid sandbox policy accepted")
	}
}

func TestConfigRejectsBadOperatorUser(t *testing.T) {
	c := DefaultConfig(t.TempDir())
	c.OperatorUsers = []string{"../admin"}
	if err := c.Validate(); err == nil {
		t.Fatal("path-like operator user accepted")
	}
}
