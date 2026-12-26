package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/packagemanager"

	"github.com/Pi-in-Go/PiG/coding/packagecontent"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func BenchmarkVerifyEmptyNodePackage(b *testing.B) {
	root, agent := b.TempDir(), b.TempDir()
	for name, body := range map[string]string{
		"package.json": `{"name":"plain-library","version":"7.0.0"}`,
		"index.js":     "module.exports = function(value) { return typeof value === 'number'; };\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	sm := codingagent.NewSettingsManager(filepath.Dir(root), agent)
	b.ReportAllocs()
	for b.Loop() {
		if err := packageManagerFor(filepath.Dir(root), sm, nil).VerifyContributesResources(root, false); err != nil {
			b.Fatal(err)
		}
	}
}

func writeBareGoExtension(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeBareGoExtensionAt(t, dir)
	return dir
}

func writeBareGoExtensionAt(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module demoext\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	source := "package demoext\n\nimport sdk \"github.com/Pi-in-Go/PiG/extensions/sdk\"\n\n" +
		"func Extension() *sdk.Extension { return sdk.New(\"demoext\") }\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
}

// D57: an npm or Git source whose installed root is a proven extension contributes no Package resources, and Pi's
// collectPackageResources loads nothing from it (package-manager.ts:1317-1340, no local-directory fallback), so the
// install is refused with the working alternatives.
func TestInstallRejectsAnExtensionDirectoryAsAPackage(t *testing.T) {
	for _, source := range []string{"git:github.com/example/demoext", "npm:demoext"} {
		t.Run(source, func(t *testing.T) {
			cwd, agentDir := t.TempDir(), t.TempDir()
			sm := codingagent.NewSettingsManager(cwd, agentDir)
			root, err := packagemanager.SourceRootForResources(cwd, agentDir, sm, source, false)
			if err != nil {
				t.Fatal(err)
			}
			writeBareGoExtensionAt(t, root)
			err = packageManagerFor(cwd, sm, nil).VerifyContributesResources(source, false)
			if err == nil {
				t.Fatalf("installing %s, a bare extension root, as a package reported success; it contributes no resources and would never load", source)
			}
			// The message has to name the working path, or the user is left knowing only that it failed.
			for _, want := range []string{"is an extension, not a package", "pig -e " + source} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

// Pi's resolveLocalExtensionSource loads a local directory that declares no Package resources as one extension
// (package-manager.ts:1377-1384), so `pig install ./ext` records the source as typed, relative to the working directory,
// and the recorded package resolves back to that directory as its one extension.
func TestInstallRecordsALocalExtensionDirectoryGivenRelativeToTheWorkingDirectory(t *testing.T) {
	for _, local := range []bool{false, true} {
		dir := writeBareGoExtension(t)
		cwd := filepath.Dir(dir)
		sm := codingagent.NewSettingsManager(cwd, t.TempDir())
		if local {
			sm.SetProjectTrusted(true)
		}
		source := "./" + filepath.Base(dir)

		if err := packageManagerFor(cwd, sm, nil).VerifyContributesResources(source, local); err != nil {
			t.Fatalf("local=%v: verify %s from its parent = %v, want no refusal", local, source, err)
		}
		if err := packageManagerFor(cwd, sm, nil).InstallAndPersist(source, local); err != nil {
			t.Fatalf("local=%v: pig install %s from its parent: %v", local, source, err)
		}
		packages := slices.Concat(sm.GetGlobalSettings().Packages, sm.GetProjectSettings().Packages)
		if len(packages) != 1 {
			t.Fatalf("local=%v: recorded packages %v, want the one installed source", local, packages)
		}
		items, err := packagemanager.CollectResolvedPackageResourceItems(cwd, sm.AgentDir(), sm, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		var extensions []string
		for _, item := range items {
			if packagecontent.Kind(item.ResourceType) == packagecontent.Extensions && item.Enabled {
				extensions = append(extensions, item.Path)
			}
		}
		if !slices.Equal(extensions, []string{dir}) {
			t.Fatalf("local=%v: installed package extensions = %v, want the directory %s itself", local, extensions, dir)
		}
	}
}

// The guard must not reject a real package. This is the case that would make the
// fix worse than the bug.
func TestInstallAcceptsAPackageUsingConventionDirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "prompts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "prompts", "review.md"), []byte("# review\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := packageManagerFor(filepath.Dir(root), codingagent.NewSettingsManager(filepath.Dir(root), t.TempDir()), nil).VerifyContributesResources(root, false); err != nil {
		t.Fatalf("a package with a conventional prompts/ directory was rejected: %v", err)
	}
}

// Every resource kind a package can contribute must keep it installable. A kind
// missing from the count would reject a package that legitimately ships only
// that kind, which is the silent inverse of the bug being fixed.
func TestEveryPackageResourceKindCountsAsAContribution(t *testing.T) {
	cases := map[string]packagecontent.Resources{
		"extensions":        {ExtensionEntries: []string{"e"}},
		"skills":            {SkillDirs: []string{"s"}},
		"prompts":           {PromptFiles: []string{"p"}},
		"themes":            {ThemeFiles: []string{"t"}},
		"agents":            {AgentFiles: []string{"a"}},
		"mcpServers":        {MCPFiles: []string{"m"}},
		"hooks":             {HookFiles: []string{"h"}},
		"agentEnvironments": {AgentEnvironments: []string{"ae"}},
	}
	for kind, resources := range cases {
		if packagemanager.PackageResourceCount(resources) != 1 {
			t.Errorf("a package contributing only %s counts as empty and would be rejected", kind)
		}
	}
	if packagemanager.PackageResourceCount(packagecontent.Resources{}) != 0 {
		t.Error("an empty package counts as contributing something; the guard would never fire")
	}
}

// The guard must prove an extension rather than infer a language. Language
// inference reports a spec for any recognized build file, so these would all be
// refused, and misnamed as extensions, if the guard trusted it. Each is a
// package Pi installs without complaint.
func TestInstallDoesNotRefuseDirectoriesThatMerelyLookLikeCode(t *testing.T) {
	cases := map[string]map[string]string{
		"plain npm package": {"package.json": `{"name":"demo","version":"1.0.0"}`},
		"npm commonjs entry": {
			"package.json": `{"name":"demo","version":"1.0.0","main":"index.js"}`,
			"index.js":     "module.exports = function isNumber(value) { return typeof value === 'number'; };\n",
		},
		"npm esm entry": {
			"package.json": `{"name":"demo","version":"1.0.0","type":"module"}`,
			"index.js":     "export default function isNumber(value) { return typeof value === 'number'; }\n",
		},
		"npm named exports only": {
			"package.json": `{"name":"demo","version":"1.0.0"}`,
			"index.js":     "export const answer = 42;\n",
		},
		"npm empty entry":                   {"package.json": `{"name":"demo","version":"1.0.0"}`, "index.js": ""},
		"typescript entry without manifest": {"index.ts": "throw new Error('install must not import code');\n"},
		"mjs entry without manifest":        {"main.mjs": "throw new Error('install must not import code');\n"},
		"npm package with pi key":           {"package.json": `{"name":"demo","pi":{"skills":["skills"]}}`},
		"go module with no factory": {
			"go.mod":  "module demo\n\ngo 1.26\n",
			"util.go": "package demo\n\nfunc Helper() {}\n",
		},
		"rust crate with no manifest": {"Cargo.toml": "[package]\nname = \"demo\"\n"},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, body := range files {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := packageManagerFor(filepath.Dir(dir), codingagent.NewSettingsManager(filepath.Dir(dir), t.TempDir()), nil).VerifyContributesResources(dir, false); err != nil {
				t.Errorf("refused a package Pi would install: %v", err)
			}
		})
	}
}
