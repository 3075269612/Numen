// Package webui loads browser UI assets and local access token configuration.
package webui

import (
	"encoding/json"
	"fmt"
	"os"

	corewebui "numen/internal/core/webui"
)

// Config is the on-disk webui.json shape.
type Config struct {
	Tokens map[string]corewebui.LocalToken `json:"tokens"`
}

// Load reads and validates a webui.json token configuration.
func Load(path string) (corewebui.TokenStore, error) {
	if path == "" {
		return &Store{tokens: map[string]corewebui.LocalToken{}}, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil, fmt.Errorf("parse webui config: %w", err)
	}
	tokens := make(map[string]corewebui.LocalToken, len(cfg.Tokens))
	for token, lt := range cfg.Tokens {
		if token == "" {
			return nil, fmt.Errorf("empty token key")
		}
		if err := lt.Validate(); err != nil {
			return nil, fmt.Errorf("token %q: %w", token, err)
		}
		tokens[token] = lt
	}
	return &Store{tokens: tokens}, nil
}

// Store is an in-memory local token store loaded from webui.json.
type Store struct {
	tokens map[string]corewebui.LocalToken
}

// NewStore returns an in-memory token store for tests and small deployments.
func NewStore(tokens map[string]corewebui.LocalToken) *Store {
	copied := make(map[string]corewebui.LocalToken, len(tokens))
	for k, v := range tokens {
		copied[k] = v
	}
	return &Store{tokens: copied}
}

// Lookup resolves a token to its local user identity.
func (s *Store) Lookup(token string) (corewebui.LocalToken, bool, error) {
	lt, ok := s.tokens[token]
	if !ok {
		return corewebui.LocalToken{}, false, nil
	}
	if lt.Enabled != nil && !*lt.Enabled {
		return corewebui.LocalToken{}, false, nil
	}
	return lt, true, nil
}

// List returns all configured tokens.
func (s *Store) List() ([]corewebui.LocalToken, error) {
	out := make([]corewebui.LocalToken, 0, len(s.tokens))
	for _, lt := range s.tokens {
		out = append(out, lt)
	}
	return out, nil
}
