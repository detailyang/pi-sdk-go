package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	piglet "github.com/Pi-in-Go/PiG/coding/piglet"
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

// --- Pre-start piglet resolver tests ---

func TestPigletModelSpec(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		p    *piglet.Piglet
		want string
	}{
		{"nil piglet", nil, ""},
		{"no model config", &piglet.Piglet{}, ""},
		{"model name only", &piglet.Piglet{Model: &piglet.ModelConfig{Name: "gpt-4o"}}, "gpt-4o"},
		{"provider and name", &piglet.Piglet{Model: &piglet.ModelConfig{Provider: "openai", Name: "gpt-4o"}}, "openai/gpt-4o"},
		{"name already has provider", &piglet.Piglet{Model: &piglet.ModelConfig{Provider: "openai", Name: "openai/gpt-4o"}}, "openai/gpt-4o"},
		{"provider only (no name)", &piglet.Piglet{Model: &piglet.ModelConfig{Provider: "openai"}}, ""},
		{"empty model config", &piglet.Piglet{Model: &piglet.ModelConfig{}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pigletModelSpec(tc.p); got != tc.want {
				t.Errorf("pigletModelSpec() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestApplyPigletPreStart_NilPiglet(t *testing.T) {
	// Should not panic or modify anything.
	flags := Args{}
	applyPigletPreStart(nil, &flags)
}

func TestResolvePiglet_NoFlagNoEnv(t *testing.T) {
	// Clean env for this test.
	for _, env := range []string{"PIG_PIGLET_PATH", "PIG_PIGLET_NAME"} {
		original := os.Getenv(env)
		t.Cleanup(func() {
			if original == "" {
				_ = os.Unsetenv(env)
			} else {
				_ = os.Setenv(env, original)
			}
		})
		_ = os.Unsetenv(env)
	}

	p, baked := resolvePiglet(map[string]any{}, nil)
	if baked {
		t.Fatal("expected baked=false for stock pig")
	}
	if p != nil {
		t.Errorf("expected nil piglet with no flags/env, got %+v", p)
	}
}

func TestResolvePiglet_FromEnvPath(t *testing.T) {
	// Write a minimal piglet YAML.
	dir := t.TempDir()
	path := filepath.Join(dir, "test.yaml")
	_ = os.WriteFile(path, []byte("name: test-piglet\n"), 0644)

	original := os.Getenv("PIG_PIGLET_PATH")
	t.Cleanup(func() {
		if original == "" {
			_ = os.Unsetenv("PIG_PIGLET_PATH")
		} else {
			_ = os.Setenv("PIG_PIGLET_PATH", original)
		}
	})
	_ = os.Setenv("PIG_PIGLET_PATH", path)

	p, baked := resolvePiglet(map[string]any{}, nil)
	if baked {
		t.Fatal("expected baked=false for env piglet")
	}
	if p == nil {
		t.Fatal("expected non-nil piglet from PIG_PIGLET_PATH")
	}
	if p.Name != "test-piglet" {
		t.Errorf("piglet name = %q, want %q", p.Name, "test-piglet")
	}
}

func TestResolvePiglet_FlagOverridesEnv(t *testing.T) {
	// Write two piglets.
	dir := t.TempDir()
	envPath := filepath.Join(dir, "env.yaml")
	_ = os.WriteFile(envPath, []byte("name: from-env\n"), 0644)
	flagPath := filepath.Join(dir, "flag.yaml")
	_ = os.WriteFile(flagPath, []byte("name: from-flag\n"), 0644)

	original := os.Getenv("PIG_PIGLET_PATH")
	t.Cleanup(func() {
		if original == "" {
			_ = os.Unsetenv("PIG_PIGLET_PATH")
		} else {
			_ = os.Setenv("PIG_PIGLET_PATH", original)
		}
	})
	_ = os.Setenv("PIG_PIGLET_PATH", envPath)

	p, baked := resolvePiglet(map[string]any{"piglet": flagPath}, nil)
	if baked {
		t.Fatal("expected baked=false for flag piglet")
	}
	if p == nil {
		t.Fatal("expected non-nil piglet from --piglet flag")
	}
	if p.Name != "from-flag" {
		t.Errorf("piglet name = %q, want %q (flag should override env)", p.Name, "from-flag")
	}
}

// TestResolvePigletResolvesExtends proves the runtime startup path receives the
// effective composition rather than silently ignoring the child's base.
func TestResolvePigletResolvesExtends(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.yaml")
	child := filepath.Join(dir, "child.yaml")
	if err := os.WriteFile(base, []byte("name: base\ndescription: inherited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(child, []byte("name: child\nextends:\n  source: local:./base.yaml\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, baked := resolvePiglet(map[string]any{"piglet": child}, nil)
	if p == nil || baked || p.Name != "child" || p.Description != "inherited" || p.Extends != nil {
		t.Fatalf("runtime Piglet = %#v baked=%t", p, baked)
	}
}

// --piglet <name> resolves the name through the Piglet search paths with the run's trust override: a bare name is never read as a file in the
// working directory, an untrusted project's .pig/piglets Piglet does not shadow the user's, and --approve (override true) selects it.
func TestResolvePigletAppliesTheTrustOverrideAndNeverReadsABareNameFromTheWorkingDirectory(t *testing.T) {
	t.Setenv("PIG_PIGLET_PATH", "")
	t.Setenv("PIG_PIGLET_NAME", "")
	t.Setenv("PIG_HOME", t.TempDir())
	t.Setenv(codingagent.ENV_AGENT_DIR, t.TempDir())
	project := t.TempDir()
	t.Chdir(project)
	write := func(path, name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("name: "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(project, "planted"), "from-working-directory")
	if p, _ := resolvePiglet(map[string]any{"piglet": "planted"}, nil); p != nil {
		t.Fatalf("--piglet planted read the working directory's file %s", p.Name)
	}

	write(filepath.Join(codingagent.PigletsDir(), "demo.yaml"), "from-user")
	write(filepath.Join(codingagent.ProjectConfigDir(project), "piglets", "demo.yaml"), "from-workspace")
	for _, tc := range []struct {
		name     string
		override *bool
		want     string
	}{
		{name: "undecided", override: nil, want: "from-user"},
		{name: "--approve", override: new(true), want: "from-workspace"},
		{name: "--no-approve", override: new(false), want: "from-user"},
	} {
		got := "<nil>"
		if p, _ := resolvePiglet(map[string]any{"piglet": "demo"}, tc.override); p != nil {
			got = p.Name
		}
		if got != tc.want {
			t.Fatalf("%s: --piglet demo = %s, want %s", tc.name, got, tc.want)
		}
	}
}

// Pi's main.ts configures the dispatcher with settingsManager.getHttpIdleTimeoutMs() only; retry.provider.timeoutMs becomes the request's
// timeoutMs (sdk.ts buildRequestOptions), not the dispatcher's idle timeout. Probed: with retry.provider.timeoutMs 1500 and a google
// endpoint that never answers (google passes no request timeout), Pi 1.1.0 waits on the 5-minute dispatcher; PiG failed after 1.5 s.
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
