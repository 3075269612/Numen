// Package entry defines the cross-entry source taxonomy shared by trace,
// approval, tool execution, and agent run records.
package entry

import "strings"

// Source identifies which user entry point started an operation.
type Source string

const (
	SourceCLI     Source = "cli"
	SourceREST    Source = "rest"
	SourceBrowser Source = "browser"
	SourceIM      Source = "im"
)

// NormalizeSource lowercases a source and leaves unknown values unchanged so
// callers can reject them explicitly.
func NormalizeSource(s string) Source {
	return Source(strings.ToLower(strings.TrimSpace(s)))
}

// IsKnown reports whether the source is one of the supported entries.
func IsKnown(s Source) bool {
	switch s {
	case SourceCLI, SourceREST, SourceBrowser, SourceIM:
		return true
	default:
		return false
	}
}

// Validate returns an error for empty or unknown source values.
func Validate(s Source) error {
	if !IsKnown(s) {
		return &Error{Message: "invalid entry source " + string(s)}
	}
	return nil
}

// Error is a structured entry validation error.
type Error struct {
	Message string
}

func (e *Error) Error() string { return e.Message }
