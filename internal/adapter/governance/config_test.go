package governance

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadParsesUppercaseRiskAndDuration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "governance.json")
	content := `{
  "maxRisk": "MEDIUM",
  "approvalEnabled": true,
  "approvalTimeout": "5m",
  "approvers": ["admin"],
  "memoryBans": {"alice": ["PROFILE"]},
  "automationWhitelist": ["memory.write", "skill.draft"],
  "sandbox": {
    "baseDir": ".",
    "maxReadBytes": 10485760,
    "maxWriteBytes": 10485760,
    "allowedEncodings": ["UTF-8"],
    "allowedWriteFormats": ["txt", "md", "csv", "json"]
  }
}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	gc, err := Load(path, ".")
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if gc.MaxRisk != "medium" {
		t.Fatalf("maxRisk not normalized: %q", gc.MaxRisk)
	}
	if gc.ApprovalTimeout.Std() != 5*time.Minute {
		t.Fatalf("approval timeout not parsed: %v", gc.ApprovalTimeout)
	}
	if !gc.ApprovalEnabled {
		t.Fatal("approvalEnabled not parsed")
	}
}
