package cli

import (
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// D654: the idle time-out a hook names replaces the default the HTTP dispatcher is configured with when settings.json names none; without one the default
// stays 300000 ms, and settings.json still wins.
func TestHTTPIdleTimeoutOverrideReachesTheDispatcher(t *testing.T) {
	t.Cleanup(func() {
		codingagent.SetDefaultHTTPIdleTimeoutMs(nil)
		_ = ai.ConfigureHTTPDispatcher(ai.DefaultHTTPIdleTimeoutMs)
	})
	configure := func(settings codingagent.Settings) int {
		t.Helper()
		if err := configureHTTPDispatcherFromSettings(codingagent.NewInMemorySettingsManager(settings)); err != nil {
			t.Fatal(err)
		}
		return ai.ConfiguredHTTPIdleTimeoutMs()
	}
	if got := configure(codingagent.Settings{}); got != 300_000 {
		t.Fatalf("default idle timeout = %d, want 300000", got)
	}
	override := 12_000
	codingagent.SetDefaultHTTPIdleTimeoutMs(&override)
	if got := configure(codingagent.Settings{}); got != 12_000 {
		t.Fatalf("overridden idle timeout = %d, want 12000", got)
	}
	named := 45_000
	if got := configure(codingagent.Settings{HTTPIdleTimeoutMs: &named}); got != 45_000 {
		t.Fatalf("settings.json idle timeout = %d, want 45000 over the override", got)
	}
}

// hookChildEnv makes the test binary run Main(--version) with a fused hook registered, and print what the hook's policy installed in PiG.
const hookChildEnv = "PIG_TEST_RETRY_HOOK_CHILD"
