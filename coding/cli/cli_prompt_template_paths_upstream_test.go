package cli

import (
	"path/filepath"
	"slices"
	"testing"
)

// upstream: main.ts:728 resolves the --prompt-template paths once against the launch directory, without trimming them, and
// resource-loader.ts reload trims and checks each local one (isLocalPath) for existence (:615-626, :1035-1036); npm: and git: sources
// are not checked.
func TestAdditionalPromptTemplatePathsAreTheLaunchResolvedLocalOnes(t *testing.T) {
	launch := t.TempDir()
	abs := filepath.Join(t.TempDir(), "abs.md")
	flags, err := resolveCLIResourceFlags(Args{PromptTemplates: []string{"nosuch.md", " lead.md", "npm:pkg", "git:github.com/user/repo", abs}}, launch)
	if err != nil {
		t.Fatal(err)
	}
	got := additionalPromptTemplatePaths(flags)
	if want := []string{filepath.Join(launch, "nosuch.md"), filepath.Join(launch, " lead.md"), abs}; !slices.Equal(got, want) {
		t.Fatalf("additionalPromptTemplatePaths = %q, want %q", got, want)
	}
}
