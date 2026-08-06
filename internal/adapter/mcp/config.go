package mcp

import (
	"encoding/json"
	"fmt"
	"os"

	coremcp "numen/internal/core/mcp"
)

// Config is the --mcp-config file contract.
type Config struct {
	Servers []coremcp.ServerConfig `json:"servers"`
}

// Load reads and validates an MCP config file. Invalid server configuration is
// an operator error and blocks startup; connection/discovery failures are not.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read mcp config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse mcp config: %w", err)
	}
	for i := range cfg.Servers {
		if err := cfg.Servers[i].Validate(); err != nil {
			return Config{}, fmt.Errorf("mcp config server %d: %w", i, err)
		}
	}
	return cfg, nil
}
