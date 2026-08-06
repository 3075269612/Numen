package document

import (
	"fmt"
	"strings"
)

// Format is the canonical document format identifier.
type Format string

const (
	FormatText     Format = "txt"
	FormatMarkdown Format = "md"
	FormatCSV      Format = "csv"
	FormatJSON     Format = "json"
	FormatDOCX     Format = "docx"
	FormatXLSX     Format = "xlsx"
)

// ParseFormat normalizes an extension or format name.
func ParseFormat(ext string) Format {
	return Format(strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), ".")))
}

// Sheet is one worksheet's data view.
type Sheet struct {
	Name    string     `json:"name"`
	Headers []string   `json:"headers,omitempty"`
	Rows    [][]string `json:"rows"`
}

// Workbook is the full xlsx data view.
type Workbook struct {
	Sheets []Sheet `json:"sheets"`
}

// ReadResult is the decoded document view.
type ReadResult struct {
	Format   Format    `json:"format"`
	Content  string    `json:"content,omitempty"`
	Workbook *Workbook `json:"workbook,omitempty"`
}

// Codec decodes and encodes one or more document formats.
type Codec interface {
	Supports(format string) bool
	Decode(format string, data []byte) (ReadResult, error)
	Encode(format string, content string) ([]byte, error)
}

// Registry resolves a codec for a format.
type Registry interface {
	Codec(format string) (Codec, bool)
}

// ErrUnsupported marks a format outside the codec scope.
var ErrUnsupported = fmt.Errorf("unsupported document format")
