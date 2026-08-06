package sandbox

import (
	"fmt"
	"path/filepath"
)

const (
	DefaultMaxBytes = 10 << 20
	DefaultEncoding = "UTF-8"
)

// DefaultWriteFormats is the v1 text write allowlist.
var DefaultWriteFormats = []string{"txt", "md", "csv", "json"}

// DefaultDocumentFormats is the document read/write allowlist.
var DefaultDocumentFormats = []string{"txt", "md", "csv", "json", "docx", "xlsx"}

// DefaultAttachmentMimes is the image attachment MIME allowlist.
var DefaultAttachmentMimes = []string{"image/png", "image/jpeg", "image/webp", "image/gif"}

// Policy bounds every file tool operation.
type Policy struct {
	BaseDir                string   `json:"baseDir"`
	MaxReadBytes           int64    `json:"maxReadBytes"`
	MaxWriteBytes          int64    `json:"maxWriteBytes"`
	MaxAttachmentBytes     int64    `json:"maxAttachmentBytes,omitempty"`
	AllowedEncodings       []string `json:"allowedEncodings"`
	AllowedWriteFormats    []string `json:"allowedWriteFormats"`
	AllowedDocumentFormats []string `json:"allowedDocumentFormats,omitempty"`
	AllowedAttachmentMimes []string `json:"allowedAttachmentMimes,omitempty"`
}

// DefaultPolicy returns governance-by-default limits for a workspace.
func DefaultPolicy(baseDir string) Policy {
	abs, err := filepath.Abs(baseDir)
	if err != nil {
		abs = baseDir
	}
	return Policy{
		BaseDir:                filepath.Clean(abs),
		MaxReadBytes:           DefaultMaxBytes,
		MaxWriteBytes:          DefaultMaxBytes,
		MaxAttachmentBytes:     DefaultMaxBytes,
		AllowedEncodings:       []string{DefaultEncoding},
		AllowedWriteFormats:    append([]string(nil), DefaultWriteFormats...),
		AllowedDocumentFormats: append([]string(nil), DefaultDocumentFormats...),
		AllowedAttachmentMimes: append([]string(nil), DefaultAttachmentMimes...),
	}
}

func (p Policy) Validate() error {
	if p.BaseDir == "" {
		return fmt.Errorf("baseDir required")
	}
	if p.MaxReadBytes <= 0 || p.MaxWriteBytes <= 0 {
		return fmt.Errorf("size limits must be positive")
	}
	if p.MaxAttachmentBytes <= 0 {
		return fmt.Errorf("attachment size limit must be positive")
	}
	if len(p.AllowedEncodings) == 0 {
		return fmt.Errorf("at least one encoding required")
	}
	if len(p.AllowedDocumentFormats) == 0 {
		return fmt.Errorf("at least one document format required")
	}
	if len(p.AllowedAttachmentMimes) == 0 {
		return fmt.Errorf("at least one attachment mime required")
	}
	return nil
}
