package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/packagecontent"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// Ports packages/coding-agent/test/suite/regressions/7187-malformed-package-manifest.test.ts.
func TestMalformedPackageManifestUpstream7187(t *testing.T) {
	root := t.TempDir()
	agentDir := filepath.Join(root, "agent")
	packageDir := filepath.Join(agentDir, "npm", "node_modules", "bad-package")
	skillPath := filepath.Join(packageDir, "skills", "bad", "SKILL.md")
	promptPath := filepath.Join(packageDir, "prompts", "valid.md")
	writeStartupFixtureFile(t, skillPath, "---\nname: bad\ndescription: Must not load\n---\n")
	writeStartupFixtureFile(t, promptPath, "Valid prompt\n")
	writeStartupFixtureFile(t, filepath.Join(packageDir, "package.json"), `{"name":"bad-package","version":"1.0.0","pi":{"skills":"./skills","prompts":["./prompts"]}}`)
	sm := codingagent.NewSettingsManager(root, agentDir)
	if err := sm.SetPackages([]codingagent.PackageSource{{Source: "npm:bad-package"}}); err != nil {
		t.Fatal(err)
	}
	if err := validateConfiguredPackagesForStartup(root, sm, allScopesLoadExtensions); err != nil {
		t.Fatal(err)
	}
	for _, skill := range collectPackageSkillPaths(root, sm, nil) {
		if packagecontent.SkillFile(skill) == skillPath {
			t.Fatal("invalid skills field loaded its conventional skill")
		}
	}
	if prompts := collectPackagePromptPaths(root, sm); !slices.Contains(prompts, promptPath) {
		t.Fatalf("valid prompt lost: %v", prompts)
	}
}

func TestConfiguredPackageManifestDiscoveryMatchesStartup(t *testing.T) {
	fixtures := "../../test/parity/scenarios/extensions-runtime/testdata/package-manifests/agent"
	home := t.TempDir()
	agentDir := filepath.Join(home, "agent")
	if err := os.CopyFS(agentDir, os.DirFS(fixtures)); err != nil {
		t.Fatal(err)
	}
	sm := codingagent.NewSettingsManager(home, agentDir)
	if err := validateConfiguredPackagesForStartup(home, sm, allScopesLoadExtensions); err != nil {
		t.Fatalf("startup preflight disagrees with discovery: %v", err)
	}
	prompts := collectPackagePromptPaths(home, sm)
	for _, name := range []string{"bad-json", "bad-extensions-type", "bad-skills-type", "bad-themes-type", "bad-missing", "vendor-claude", "vendor-cursor", "vendor-plugin", "context-mode-no-pi"} {
		want := filepath.Join(agentDir, "packages", name, "prompts", name+"-prompt.md")
		if !slices.Contains(prompts, want) {
			t.Errorf("missing valid prompt %s: %v", want, prompts)
		}
	}
	suppressed := filepath.Join(agentDir, "packages", "bad-prompts-type", "prompts", "bad-prompts-type-prompt.md")
	if slices.Contains(prompts, suppressed) {
		t.Errorf("malformed field must not enable its conventional directory: %v", prompts)
	}
}
