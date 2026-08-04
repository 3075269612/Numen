package governance

import (
	"encoding/json"
	"os"

	coregovernance "numen/internal/core/governance"
)

// Load reads a governance JSON config; an empty path returns defaults.
func Load(path, baseDir string) (coregovernance.GovernanceConfig, error) {
	gc := coregovernance.DefaultConfig(baseDir)
	if path == "" {
		return gc, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return gc, err
	}
	if err := json.Unmarshal(b, &gc); err != nil {
		return gc, err
	}
	gc.Normalize()
	if err := gc.Validate(); err != nil {
		return gc, err
	}
	return gc, nil
}
