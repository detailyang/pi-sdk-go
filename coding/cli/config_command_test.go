package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

func TestProjectPackageDeltaPreservesStrictManifestValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(*testing.T, string) string
		// want is the validator's rejection for this escape, not merely any error.
		want []string
	}{
		"lexical traversal": {func(t *testing.T, root string) string { return `{"name":"pkg","pi":{"prompts":["../outside.md"]}}` }, []string{`prompts manifest entry "../outside.md": package resource `, " escapes package root "}},
		"absolute path":     {func(t *testing.T, root string) string { return `{"name":"pkg","pi":{"prompts":["/tmp/outside.md"]}}` }, []string{`prompts manifest entry "/tmp/outside.md" is not a package-relative path`}},
		"symlink escape": {func(t *testing.T, root string) string {
			outside := t.TempDir()
			if err := os.WriteFile(filepath.Join(outside, "escape.md"), []byte("escape"), 0o644); err != nil {
				t.Fatal(err)
			}
			// A directory link: on Windows a junction, which escapes the Package root as a symbolic link does.
			testenv.RequireDirectoryLink(t, outside, filepath.Join(root, "outside"))
			return `{"name":"pkg","pi":{"prompts":["outside/escape.md"]}}`
		}, []string{`prompts manifest entry "outside/escape.md": package resource `, " resolves outside package root "}},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			cwd, agentDir, packageRoot := filepath.Join(root, "work"), filepath.Join(root, "agent"), filepath.Join(root, "pkg")
			for _, dir := range []string{cwd, agentDir, packageRoot} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(packageRoot, "package.json"), []byte(tc.prepare(t, packageRoot)), 0o644); err != nil {
				t.Fatal(err)
			}
			settings := codingagent.NewSettingsManager(cwd, agentDir)
			if err := settings.SetPackages([]codingagent.PackageSource{{Source: packageRoot}}); err != nil {
				t.Fatal(err)
			}
			projectSource, err := filepath.Rel(filepath.Join(cwd, ".pig"), packageRoot)
			if err != nil {
				t.Fatal(err)
			}
			if err := settings.SetProjectPackages([]codingagent.PackageSource{{Source: filepath.ToSlash(projectSource), Autoload: new(false), Prompts: []string{"-prompts/unused.md"}}}); err != nil {
				t.Fatal(err)
			}
			settings.Reload()
			err = startupPackageValidationError(cwd, settings)
			if err == nil {
				t.Fatal("project delta weakened strict Package validation")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("validation error=%v; want the rejection containing %q", err, want)
				}
			}
		})
	}
}
