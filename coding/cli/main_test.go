package cli

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func assertNoTopLevelVersionJSON(t *testing.T, output string) {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal([]byte(output), &document); err != nil {
		t.Fatal(err)
	}
	if _, exists := document["version"]; exists {
		t.Fatalf("JSON output exposed a Pig-owned format version: %s", output)
	}
}

// versionChildEnv is the environment for a pig subprocess: the caller's environment with every variable that selects the
// agent directory pointed at a fresh temporary directory.
func versionChildEnv(t *testing.T) []string {
	t.Helper()
	managed := []string{"HOME", "PIG_HOME", "PI_HOME", "PIG_CODING_AGENT_DIR", "PI_CODING_AGENT_DIR"}
	env := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(managed, name)
	})
	for _, name := range managed {
		env = append(env, name+"="+t.TempDir())
	}
	return env
}

func TestConfigureHTTPDispatcherFromSettings_UsesSettingsIdleTimeout(t *testing.T) {
	before := ai.ConfiguredHTTPIdleTimeoutMs()
	t.Cleanup(func() {
		if err := ai.ConfigureHTTPDispatcher(before); err != nil {
			t.Fatalf("restore ConfigureHTTPDispatcher: %v", err)
		}
	})

	idleTimeout := 12_345
	sm := &codingagent.SettingsManager{}
	sm.ApplyOverrides(codingagent.Settings{HTTPIdleTimeoutMs: &idleTimeout})

	if err := configureHTTPDispatcherFromSettings(sm); err != nil {
		t.Fatalf("configureHTTPDispatcherFromSettings: %v", err)
	}
	if got := ai.ConfiguredHTTPIdleTimeoutMs(); got != idleTimeout {
		t.Fatalf("ConfiguredHTTPIdleTimeoutMs() = %d, want %d", got, idleTimeout)
	}
}

func TestConfigureHTTPDispatcherFromSettings_NilUsesDefault(t *testing.T) {
	before := ai.ConfiguredHTTPIdleTimeoutMs()
	t.Cleanup(func() {
		if err := ai.ConfigureHTTPDispatcher(before); err != nil {
			t.Fatalf("restore ConfigureHTTPDispatcher: %v", err)
		}
	})

	if err := ai.ConfigureHTTPDispatcher(1); err != nil {
		t.Fatalf("prime ConfigureHTTPDispatcher: %v", err)
	}
	if err := configureHTTPDispatcherFromSettings(nil); err != nil {
		t.Fatalf("configureHTTPDispatcherFromSettings(nil): %v", err)
	}
	if got := ai.ConfiguredHTTPIdleTimeoutMs(); got != ai.DefaultHTTPIdleTimeoutMs {
		t.Fatalf("ConfiguredHTTPIdleTimeoutMs() = %d, want %d", got, ai.DefaultHTTPIdleTimeoutMs)
	}
}

func TestConfigureHTTPDispatcherFromSettings_WiresProviderRetry(t *testing.T) {
	beforeR, beforeD := ai.ConfiguredProviderRetry()
	t.Cleanup(func() {
		if err := ai.ConfigureProviderRetry(beforeR, beforeD); err != nil {
			t.Fatalf("restore ConfigureProviderRetry: %v", err)
		}
	})

	delay := 7000
	sm := &codingagent.SettingsManager{}
	sm.ApplyOverrides(codingagent.Settings{
		Retry: &codingagent.RetrySettingsJSON{
			Provider: &codingagent.ProviderRetrySettings{MaxRetries: new(2), MaxRetryDelayMs: &delay},
		},
	})

	if err := configureHTTPDispatcherFromSettings(sm); err != nil {
		t.Fatalf("configureHTTPDispatcherFromSettings: %v", err)
	}
	if gotR, gotD := ai.ConfiguredProviderRetry(); gotR != 2 || gotD != 7000 {
		t.Fatalf("ConfiguredProviderRetry() = (%d, %d), want (2, 7000)", gotR, gotD)
	}
}

func TestConfigureHTTPDispatcherFromSettings_ProviderTimeoutIsNotTheIdleTimeout(t *testing.T) {
	before := ai.ConfiguredHTTPIdleTimeoutMs()
	t.Cleanup(func() {
		if err := ai.ConfigureHTTPDispatcher(before); err != nil {
			t.Fatalf("restore ConfigureHTTPDispatcher: %v", err)
		}
	})
	idleTimeout, providerTimeout := 23_456, 1_500
	sm := &codingagent.SettingsManager{}
	sm.ApplyOverrides(codingagent.Settings{
		HTTPIdleTimeoutMs: &idleTimeout,
		Retry:             &codingagent.RetrySettingsJSON{Provider: &codingagent.ProviderRetrySettings{TimeoutMs: &providerTimeout}},
	})
	if err := configureHTTPDispatcherFromSettings(sm); err != nil {
		t.Fatalf("configureHTTPDispatcherFromSettings: %v", err)
	}
	if got := ai.ConfiguredHTTPIdleTimeoutMs(); got != idleTimeout {
		t.Fatalf("ConfiguredHTTPIdleTimeoutMs() = %d, want httpIdleTimeoutMs %d", got, idleTimeout)
	}
}
