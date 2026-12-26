package cli

import (
	"os"
	"path/filepath"
	"testing"
)

const goodPackageJSON = `{
  "name": "@acme/review",
  "version": "1.2.0",
  "description": "Review helpers for PiG",
  "keywords": ["pig-package", "review"],
  "repository": {"type": "git", "url": "git+https://github.com/acme/review.git"},
  "pi": {"extensions": ["extensions/*"]}
}`

func writePublishablePackage(t *testing.T, packageJSON string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{
		"package.json":               packageJSON,
		"extensions/runner/index.js": "export default function extension(pi) {}\n",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func mustEval(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}
