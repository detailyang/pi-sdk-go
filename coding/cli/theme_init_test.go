package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/tui"
)

// writeCustomTheme writes the built-in dark theme as `<agentDir>/themes/<file>.json` with the JSON name and accent given.
func writeCustomTheme(t *testing.T, agentDir, file, name, accent string) {
	t.Helper()
	darkJSON, err := os.ReadFile(filepath.Join("..", "..", "tui", "theme_dark.json"))
	if err != nil {
		t.Fatal(err)
	}
	var theme map[string]any
	if err := json.Unmarshal(darkJSON, &theme); err != nil {
		t.Fatal(err)
	}
	theme["name"] = name
	theme["colors"].(map[string]any)["accent"] = accent
	data, err := json.Marshal(theme)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(agentDir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "themes", file+".json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// theme.ts:756-770 initTheme(themeName, enableWatcher): with the watcher enabled a successfully loaded custom theme follows edits to its file
// (startThemeWatcher, theme.ts); without it, or when the theme fails to load, no watcher runs and an edit changes nothing. The config selector passes true (config-selector.ts:22).
func TestInitThemeWatcherFollowsEditsOnlyWhenEnabled(t *testing.T) {
	accentAfterEdit := func(t *testing.T, enable bool, name string) (string, bool) {
		t.Helper()
		closeThemeWatcher()
		agentDir := t.TempDir()
		t.Setenv("PIG_CODING_AGENT_DIR", agentDir)
		t.Setenv("PI_CODING_AGENT_DIR", agentDir)
		writeCustomTheme(t, agentDir, "mine", "mine", "#102030")
		t.Cleanup(func() { closeThemeWatcher(); tui.SetThemeRegistry(nil); tui.SetTheme("dark") })
		tui.SetThemeRegistry(nil)
		tui.SetTheme("dark")
		initTheme(name, enable)
		if themeWatcher != nil != (enable && name == "mine") {
			t.Fatalf("watcher running = %v for initTheme(%q, %v)", themeWatcher != nil, name, enable)
		}
		writeCustomTheme(t, agentDir, "mine", "mine", "#a1b2c3")
		window := time.Second
		if enable && name == "mine" {
			window = 5 * time.Second
		}
		deadline := time.Now().Add(window)
		for time.Now().Before(deadline) {
			if tui.ActiveTheme().GetResolvedThemeColors()["accent"] == "#a1b2c3" {
				return "#a1b2c3", true
			}
			time.Sleep(50 * time.Millisecond)
		}
		return tui.ActiveTheme().GetResolvedThemeColors()["accent"], false
	}
	if got, followed := accentAfterEdit(t, true, "mine"); !followed {
		t.Errorf("with the watcher enabled the active theme accent stayed %q after the file changed", got)
	}
	if got, followed := accentAfterEdit(t, false, "mine"); followed {
		t.Errorf("without the watcher the active theme accent changed to %q", got)
	}
	if _, followed := accentAfterEdit(t, true, "missing"); followed {
		t.Error("a theme that failed to load started the watcher")
	}
}
