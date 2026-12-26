package cli

// pi: packages/coding-agent/src/modes/interactive/components/config-selector.ts

import (
	"testing"

	"github.com/Pi-in-Go/PiG/internal/resolvepath"
	"github.com/Pi-in-Go/PiG/tui"
)

// Pi 1be312b4 (#11588) config-selector.ts getResourceItemKey: a global and a project resource whose paths differ in casing only are one item on Windows, and
// two on a case-sensitive platform.
func TestConfigItemKeyFoldsPathCasingOnWindows(t *testing.T) {
	t.Cleanup(resolvepath.OverridePlatform("linux")) // the first half pins POSIX rules, whatever the host
	global := tui.ResourceItem{ResourceType: tui.ResourceSkills, Path: `C:\Users\Me\skills\demo\SKILL.md`}
	project := tui.ResourceItem{ResourceType: tui.ResourceSkills, Path: `c:\users\me\skills\demo\skill.md`}
	restore := resolvepath.OverridePlatform("linux")
	if configItemKey(global) == configItemKey(project) {
		restore()
		t.Fatal("case-sensitive platform: two casings of one path share a key")
	}
	restore()
	t.Cleanup(resolvepath.OverridePlatform("windows"))
	if configItemKey(global) != configItemKey(project) {
		t.Fatalf("Windows: keys %q and %q differ", configItemKey(global), configItemKey(project))
	}
	if configItemKey(global) == configItemKey(tui.ResourceItem{ResourceType: tui.ResourcePrompts, Path: global.Path}) {
		t.Fatal("two resource types share a key")
	}
}
