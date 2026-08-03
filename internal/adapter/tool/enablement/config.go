package enablement

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"numen/internal/core/tool"
)

// Load reads an enablement config file; a missing file yields an empty policy.
func Load(path string) (*tool.Enablement, error) {
	if path == "" {
		return nil, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &tool.Enablement{}, nil
		}
		return nil, fmt.Errorf("read enablement config: %w", err)
	}
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	var e tool.Enablement
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, fmt.Errorf("invalid enablement config: %w", err)
	}
	return &e, nil
}

// Validate rejects references to tools not present in the registry.
func Validate(e *tool.Enablement, known []string) error {
	if e == nil {
		return nil
	}
	knownSet := map[string]bool{}
	for _, n := range known {
		knownSet[n] = true
	}
	check := func(scopes map[string][]string, layer string) error {
		for _, names := range scopes {
			for _, n := range names {
				if !knownSet[n] {
					return fmt.Errorf("enablement %s references unknown tool %q", layer, n)
				}
			}
		}
		return nil
	}
	if err := check(e.User, "user"); err != nil {
		return err
	}
	if err := check(e.Session, "session"); err != nil {
		return err
	}
	if err := check(e.Run, "run"); err != nil {
		return err
	}
	return nil
}
