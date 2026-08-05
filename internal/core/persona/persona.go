package persona

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"numen/internal/core/governance"
)

const (
	MaxNameLen      = 200
	MaxTextFieldLen = 8000
	MaxExampleLen   = 2000
	MaxExamples     = 50
	MaxStyleIDs     = 100
	MaxJSONBytes    = 100 * 1024
)

var ErrNotFound = errors.New("persona not found")

var sensitivePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`),
	regexp.MustCompile(`\b1[3-9]\d{9}\b`),
	regexp.MustCompile(`(?i)\b(?:password|passwd|api[_-]?key|secret|token|authorization)\s*[:=]\s*\S+`),
	regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]+`),
	regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}\b`),
	regexp.MustCompile(`(?i)\b(?:userId|sessionId|characterId|email|phone|password|token)\s*[:=]\s*\S+`),
}

// RoleCard is one user-owned persona definition.
type RoleCard struct {
	UserID          string    `json:"userId,omitempty"`
	RoleID          string    `json:"roleId"`
	Name            string    `json:"name"`
	Setting         string    `json:"setting"`
	WorldBackground string    `json:"worldBackground"`
	ReplyStyle      string    `json:"replyStyle"`
	ExampleDialogs  []string  `json:"exampleDialogs,omitempty"`
	StyleIDs        []string  `json:"styleIds,omitempty"`
	Enabled         bool      `json:"enabled"`
	Version         int       `json:"version"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// StyleEntry is one user-owned reusable output style.
type StyleEntry struct {
	UserID    string    `json:"userId,omitempty"`
	StyleID   string    `json:"styleId"`
	Name      string    `json:"name"`
	Format    string    `json:"format"`
	Tone      string    `json:"tone"`
	Splitting string    `json:"splitting"`
	Enabled   bool      `json:"enabled"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ValidID reports whether an identifier is path-safe for persona storage.
func ValidID(id string) bool {
	return governance.ValidID(id)
}

func ValidateUserID(userID string) error {
	if !ValidID(userID) {
		return fmt.Errorf("invalid userId")
	}
	return nil
}

func ValidatePayloadSize(data []byte) error {
	if len(data) > MaxJSONBytes {
		return fmt.Errorf("persona payload exceeds %d bytes", MaxJSONBytes)
	}
	return nil
}

// ValidateRoleCard checks required fields, bounds, identifier safety, and privacy.
func ValidateRoleCard(c RoleCard) error {
	if err := ValidateUserID(c.UserID); err != nil {
		return err
	}
	if !ValidID(c.RoleID) {
		return fmt.Errorf("invalid roleId")
	}
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if strings.TrimSpace(c.Setting) == "" {
		return fmt.Errorf("setting is required")
	}
	if strings.TrimSpace(c.WorldBackground) == "" {
		return fmt.Errorf("worldBackground is required")
	}
	if strings.TrimSpace(c.ReplyStyle) == "" {
		return fmt.Errorf("replyStyle is required")
	}
	if len(c.Name) > MaxNameLen {
		return fmt.Errorf("name exceeds %d chars", MaxNameLen)
	}
	for field, value := range map[string]string{
		"setting":         c.Setting,
		"worldBackground": c.WorldBackground,
		"replyStyle":      c.ReplyStyle,
	} {
		if len(value) > MaxTextFieldLen {
			return fmt.Errorf("%s exceeds %d chars", field, MaxTextFieldLen)
		}
	}
	if len(c.ExampleDialogs) > MaxExamples {
		return fmt.Errorf("exampleDialogs exceeds %d entries", MaxExamples)
	}
	for _, d := range c.ExampleDialogs {
		if len(d) > MaxExampleLen {
			return fmt.Errorf("exampleDialog exceeds %d chars", MaxExampleLen)
		}
	}
	if len(c.StyleIDs) > MaxStyleIDs {
		return fmt.Errorf("styleIds exceeds %d entries", MaxStyleIDs)
	}
	seen := map[string]bool{}
	for _, id := range c.StyleIDs {
		if !ValidID(id) {
			return fmt.Errorf("invalid styleId %q", id)
		}
		if seen[id] {
			return fmt.Errorf("duplicate styleId %q", id)
		}
		seen[id] = true
	}
	if containsSensitive(c.Name, c.Setting, c.WorldBackground, c.ReplyStyle) {
		return fmt.Errorf("role card contains privacy-sensitive content")
	}
	for _, d := range c.ExampleDialogs {
		if containsSensitive(d) {
			return fmt.Errorf("role card example contains privacy-sensitive content")
		}
	}
	return nil
}

// ValidateStyleEntry checks required fields, bounds, identifier safety, and privacy.
func ValidateStyleEntry(s StyleEntry) error {
	if err := ValidateUserID(s.UserID); err != nil {
		return err
	}
	if !ValidID(s.StyleID) {
		return fmt.Errorf("invalid styleId")
	}
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if strings.TrimSpace(s.Format) == "" {
		return fmt.Errorf("format is required")
	}
	if strings.TrimSpace(s.Tone) == "" {
		return fmt.Errorf("tone is required")
	}
	if strings.TrimSpace(s.Splitting) == "" {
		return fmt.Errorf("splitting is required")
	}
	if len(s.Name) > MaxNameLen {
		return fmt.Errorf("name exceeds %d chars", MaxNameLen)
	}
	for field, value := range map[string]string{
		"format":    s.Format,
		"tone":      s.Tone,
		"splitting": s.Splitting,
	} {
		if len(value) > MaxTextFieldLen {
			return fmt.Errorf("%s exceeds %d chars", field, MaxTextFieldLen)
		}
	}
	if containsSensitive(s.Name, s.Format, s.Tone, s.Splitting) {
		return fmt.Errorf("style entry contains privacy-sensitive content")
	}
	return nil
}

func containsSensitive(values ...string) bool {
	for _, value := range values {
		for _, re := range sensitivePatterns {
			if re.MatchString(value) {
				return true
			}
		}
	}
	return false
}
