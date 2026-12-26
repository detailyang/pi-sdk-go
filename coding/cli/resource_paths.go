package cli

import "path/filepath"

func canonicalPath(path string) string {
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	if physical, err := filepath.EvalSymlinks(path); err == nil {
		path = physical
	}
	return filepath.Clean(path)
}

func canonicalStatusPath(path string) string {
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	return filepath.Clean(resolveExistingPrefix(path))
}

// resolveExistingPrefix resolves the symbolic links of the longest existing leading part of the absolute path and appends the rest.
func resolveExistingPrefix(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return resolved
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(resolveExistingPrefix(parent), filepath.Base(path))
}
