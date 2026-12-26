package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

func TestRawPigContainsNoUnnamespacedAdditiveState(t *testing.T) {
	root := testenv.ModuleRoot(t)
	forbidden := []string{
		"platform.json", "marketplace-credentials.json", "marketplaces.json",
		"capability-index.json", "harness-overlay", "harness.json",
		"web-search.json", "source/extensions/sdk", "PLATFORM_DIR",
		`ConfigRoot(), "builders.json"`, `ConfigRoot(), "plugins"`,
	}
	var found []string
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == ".upstream" || entry.Name() == "testdata" || entry.Name() == "tmp" {
				return filepath.SkipDir
			}
			// apps/pig-roam is a separate nested GUI application module excluded from cmd/pig.
			if rel, relErr := filepath.Rel(root, path); relErr == nil && filepath.ToSlash(rel) == "apps/pig-roam" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, phrase := range forbidden {
			if strings.Contains(string(data), phrase) {
				rel, relErr := filepath.Rel(root, path)
				if relErr != nil {
					rel = path
				}
				found = append(found, filepath.ToSlash(rel)+": "+phrase)
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("scan raw Pig sources: %v", err)
	}
	if len(found) > 0 {
		t.Fatalf("raw Pig contains unnamespaced additive state: %s", strings.Join(found, ", "))
	}
}

// TestRawPigContainsNoPlatformAPIPaths locks the product boundary: platform
// HTTP routes belong to external extensions, not Stock PiG.
func TestRawPigContainsNoPlatformAPIPaths(t *testing.T) {
	root := testenv.ModuleRoot(t)
	var found []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == ".upstream" || entry.Name() == "testdata" || entry.Name() == "tmp" {
				return filepath.SkipDir
			}
			// The Kubernetes benchmark runner and the separate nested PiG Roam GUI application module (excluded from cmd/pig) are not part of Stock PiG.
			if rel, relErr := filepath.Rel(root, path); relErr == nil && (filepath.ToSlash(rel) == "bench/k8s" || filepath.ToSlash(rel) == "internal/modelgen" || filepath.ToSlash(rel) == "apps/pig-roam") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		containsPlatformPath, err := containsPlatformAPIPath(data)
		if err != nil {
			return err
		}
		if containsPlatformPath {
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				rel = path
			}
			found = append(found, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scan raw Pig sources: %v", err)
	}
	if len(found) > 0 {
		t.Fatalf("raw Pig contains platform API paths in production sources: %s", strings.Join(found, ", "))
	}
}

func containsPlatformAPIPath(source []byte) (bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "source.go", source, 0)
	if err != nil {
		return false, err
	}
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return true
		}
		value, unquoteErr := strconv.Unquote(literal.Value)
		if unquoteErr != nil || !strings.Contains(value, "/api/v1/") {
			return true
		}
		parsed, parseErr := url.Parse(value)
		if parseErr == nil && parsed.IsAbs() && parsed.Host != "" {
			return true
		}
		found = true
		return false
	})
	return found, nil
}

func TestContainsPlatformAPIPathDistinguishesExternalURLs(t *testing.T) {
	tests := []struct {
		name   string
		value  string
		wanted bool
	}{
		{name: "relative platform route", value: `package p; const route = "/api/v1/agents"`, wanted: true},
		{name: "external provider URL", value: `package p; const endpoint = "https://openrouter.ai/api/v1/auth/keys"`},
		{name: "comment only", value: "package p // /api/v1/agents\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := containsPlatformAPIPath([]byte(test.value))
			if err != nil {
				t.Fatalf("containsPlatformAPIPath: %v", err)
			}
			if got != test.wanted {
				t.Fatalf("containsPlatformAPIPath = %v, want %v", got, test.wanted)
			}
		})
	}
}
