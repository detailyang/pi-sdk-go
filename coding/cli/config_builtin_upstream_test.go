package cli

// pi: packages/coding-agent/src/cli/config-selector.ts

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/tui"
)

// Ports .upstream/v0.99.1/packages/coding-agent/src/core/package-manager.ts:190-198 (resourcePrecedenceRank): built-in extensions
// load after file and package extensions, whichever scope enables them.
func TestResourcePrecedenceRankPlacesBuiltinExtensionsLast(t *testing.T) {
	builtin := func(scope string) tui.ResourceItem {
		return tui.ResourceItem{ResourceType: tui.ResourceExtensions, Source: "builtin", Scope: scope, Origin: "top-level"}
	}
	pkg := tui.ResourceItem{ResourceType: tui.ResourceExtensions, Source: "npm:x", Scope: "project", Origin: "package"}
	for _, scope := range []string{"user", "project"} {
		if got := resourcePrecedenceRank(builtin(scope)); got != 5 {
			t.Errorf("rank(builtin, %s) = %d, want 5", scope, got)
		}
	}
	if resourcePrecedenceRank(builtin("project")) <= resourcePrecedenceRank(pkg) {
		t.Error("a built-in extension does not rank after a package extension")
	}
}

// Ports .upstream/v0.99.1/packages/coding-agent/src/modes/interactive/components/config-selector.ts:88-90,138-139: the group of a
// built-in resource is labelled by its scope and its item is named without the `builtin:` prefix.
func TestBuiltinResourceGroupLabelAndDisplayName(t *testing.T) {
	items := []tui.ResourceItem{
		{Path: "builtin:mcp", Enabled: true, ResourceType: tui.ResourceExtensions, Scope: "user", Origin: "top-level", Source: "builtin"},
		{Path: "builtin:llama.cpp", Enabled: true, ResourceType: tui.ResourceExtensions, Scope: "project", Origin: "top-level", Source: "builtin"},
	}
	groups := tui.BuildResourceGroups(items)
	var labels, names []string
	for _, group := range groups {
		labels = append(labels, group.Label)
		for _, subgroup := range group.Subgroups {
			for _, item := range subgroup.Items {
				names = append(names, item.DisplayName)
			}
		}
	}
	if want := []string{"Built-in", "Built-in (project override)"}; !slices.Equal(labels, want) {
		t.Errorf("labels = %q, want %q", labels, want)
	}
	if want := []string{"mcp", "llama.cpp"}; !slices.Equal(names, want) {
		t.Errorf("display names = %q, want %q", names, want)
	}
}
