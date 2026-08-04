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
			ancestor, aerr := firstExisting(target)
			if aerr != nil {
				return "", fmt.Errorf("%w: path resolve failed", ErrEscape)
			}
			realAncestor := realBase
			if filepath.Clean(ancestor) != filepath.Clean(baseDir) {
				fi, lerr := os.Lstat(ancestor)
				if lerr != nil {
					return "", fmt.Errorf("%w: ancestor stat failed: %v", ErrEscape, lerr)
				}
				if fi.Mode()&os.ModeSymlink != 0 {
					resolved, rerr := filepath.EvalSymlinks(ancestor)
					if rerr != nil {
						return "", fmt.Errorf("%w: ancestor symlink resolve failed: %v", ErrEscape, rerr)
					}
					realAncestor = resolved
				} else {
					realAncestor = filepath.Clean(ancestor)
				}
			}
			if !Within(realBase, realAncestor) {
				return "", fmt.Errorf("%w: symlink/junction target outside baseDir", ErrEscape)
			}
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

// ResolveCreate resolves a path for writing, creates the parent directory,
// and re-validates the real parent before returning.
func ResolveCreate(baseDir, p string) (string, error) {
	target, err := Resolve(baseDir, p)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	realBase, err := filepath.EvalSymlinks(baseDir)
	if err != nil {
		realBase = filepath.Clean(baseDir)
	}
	realParent, err := filepath.EvalSymlinks(dir)
	if err != nil {
		fi, lerr := os.Lstat(dir)
		if lerr != nil {
			return "", fmt.Errorf("%w: created parent stat failed: %v", ErrEscape, lerr)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: created parent symlink resolve failed: %v", ErrEscape, err)
		}
		realParent = filepath.Clean(dir)
	}
	if !Within(realBase, realParent) {
		return "", fmt.Errorf("%w: symlink/junction target outside baseDir", ErrEscape)
	}
	return target, nil
}

// firstExisting walks upward to the nearest existing path component.
func firstExisting(p string) (string, error) {
	cur := filepath.Clean(p)
	for {
		if _, err := os.Stat(cur); err == nil {
			return cur, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", os.ErrNotExist
		}
		cur = parent
	}
}

// Within reports whether target is base itself or lexically inside base.
func Within(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}
