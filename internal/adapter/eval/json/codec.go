// Package evaljson reads and writes golden case sets and evaluation reports.
package evaljson

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"numen/internal/core/eval"
)

// LoadCases reads and parses a golden case set file.
func LoadCases(path string) (eval.CaseSet, error) {
	var cs eval.CaseSet
	if err := readJSON(path, &cs); err != nil {
		return eval.CaseSet{}, err
	}
	return cs, nil
}

// LoadReport reads and parses an evaluation report file.
func LoadReport(path string) (eval.EvalReport, error) {
	var rep eval.EvalReport
	if err := readJSON(path, &rep); err != nil {
		return eval.EvalReport{}, err
	}
	return rep, nil
}

// WriteReport writes an evaluation report as pretty-printed JSON.
func WriteReport(path string, report eval.EvalReport) error {
	return WriteJSON(path, report)
}

// WriteJSON writes any value as pretty-printed JSON, creating parent dirs.
func WriteJSON(path string, v any) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create report dir: %w", err)
		}
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func readJSON(path string, out any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}
