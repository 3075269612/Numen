package codec

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"numen/internal/core/document"
)

type textCodec struct{}

func (textCodec) Supports(format string) bool {
	switch document.ParseFormat(format) {
	case document.FormatText, document.FormatMarkdown, document.FormatCSV, document.FormatJSON:
		return true
	default:
		return false
	}
}

func (textCodec) Decode(format string, data []byte) (document.ReadResult, error) {
	if !utf8.Valid(data) {
		return document.ReadResult{}, fmt.Errorf("document is not valid UTF-8")
	}
	if err := validateTextFormat(format, data); err != nil {
		return document.ReadResult{}, err
	}
	return document.ReadResult{Format: document.ParseFormat(format), Content: string(data)}, nil
}

func (textCodec) Encode(format string, content string) ([]byte, error) {
	if !utf8.ValidString(content) {
		return nil, fmt.Errorf("content is not valid UTF-8")
	}
	if err := validateTextFormat(format, []byte(content)); err != nil {
		return nil, err
	}
	return []byte(content), nil
}

func validateTextFormat(format string, data []byte) error {
	switch document.ParseFormat(format) {
	case document.FormatJSON:
		if !json.Valid(data) {
			return fmt.Errorf("json document is invalid")
		}
	case document.FormatCSV:
		r := csv.NewReader(bytes.NewReader(data))
		r.FieldsPerRecord = -1
		if _, err := r.ReadAll(); err != nil {
			return fmt.Errorf("csv document is invalid: %w", err)
		}
	}
	return nil
}
