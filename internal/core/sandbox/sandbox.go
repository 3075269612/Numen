package sandbox

import (
	"fmt"
	"path/filepath"
)

const (
	DefaultMaxBytes = 10 << 20
	DefaultEncoding = "UTF-8"
)

// DefaultWriteFormats is the v1 document/format allowlist.
var DefaultWriteFormats = []string{"txt", "md", "csv", "json"}

// Policy bounds every file tool operation.
type Policy struct {
	BaseDir             string   `json:"baseDir"`
	MaxReadBytes        int64    `json:"maxReadBytes"`
	MaxWriteBytes       int64    `json:"maxWriteBytes"`
	AllowedEncodings    []string `json:"allowedEncodings"`
	AllowedWriteFormats []string `json:"allowedWriteFormats"`
}

// DefaultPolicy returns governance-by-default limits for a workspace.
func DefaultPolicy(baseDir string) Policy {
	abs, err := filepath.Abs(baseDir)
	if err != nil {
		abs = baseDir
	}
	return Policy{
		BaseDir:             filepath.Clean(abs),
		MaxReadBytes:        DefaultMaxBytes,
		MaxWriteBytes:       DefaultMaxBytes,
		AllowedEncodings:    []string{DefaultEncoding},
		AllowedWriteFormats: append([]string(nil), DefaultWriteFormats...),
	}
}

func (p Policy) Validate() error {
	if p.BaseDir == "" {
		return fmt.Errorf("baseDir required")
	}
	if p.MaxReadBytes <= 0 || p.MaxWriteBytes <= 0 {
		return fmt.Errorf("size limits must be positive")
	}
	if len(p.AllowedEncodings) == 0 {
		return fmt.Errorf("at least one encoding required")
	}
	return nil
}
