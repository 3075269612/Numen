package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var ErrEscape = errors.New("path escapes workspace sandbox")

// Resolve maps a workspace-relative path to a safe absolute path inside baseDir.
func Resolve(baseDir, p string) (string, error) {
	if filepath.IsAbs(p) {
		return "", fmt.Errorf("%w: absolute path", ErrEscape)
	}
	clean := filepath.Clean(p)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: parent traversal", ErrEscape)
	}
	target := filepath.Join(baseDir, clean)

	realBase, err := filepath.EvalSymlinks(baseDir)
	if err != nil {
		realBase = filepath.Clean(baseDir)
	}
	realTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		if os.IsNotExist(err) {
			realTarget = filepath.Clean(target)
		} else {
			if fi, lerr := os.Lstat(target); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
				return "", fmt.Errorf("%w: symlink/junction target outside baseDir", ErrEscape)
			}
			realTarget = filepath.Clean(target)
		}
	}
	if !Within(realBase, realTarget) {
		return "", fmt.Errorf("%w: symlink/junction target outside baseDir", ErrEscape)
	}
	return target, nil
}

// Within reports whether target is base itself or lexically inside base.
func Within(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}
