package cli

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// --tools selects the tools in its own order, as Pi does: main.ts:545-546 copies the --tools list into options.tools,
// sdk.ts:271-276 takes initialActiveToolNames from it in the given order, agent-session.ts:3552-3562 activates them in
// that order (a Set keeps the first occurrence) and system-prompt.ts lists them in that order. A repeated name stays once,
// at its first position, and an excluded one is dropped.
func TestToolsFlagSelectsToolsInItsOrder(t *testing.T) {
	build := buildToolOrderRuntime(t, "--tools", "grep,read,grep,bash,find", "--exclude-tools", "find")
	if want := []string{"grep", "read", "bash"}; !slices.Equal(build.AgentToolNames, want) {
		t.Fatalf("--tools grep,read,grep,bash,find --exclude-tools find selected %v, want %v", build.AgentToolNames, want)
	}
	grep, read, bash := strings.Index(build.SystemPrompt, "- grep:"), strings.Index(build.SystemPrompt, "- read:"), strings.Index(build.SystemPrompt, "- bash:")
	if grep < 0 || read < 0 || bash < 0 || grep > read || read > bash {
		t.Fatalf("system prompt lists the tools out of the --tools order (grep %d, read %d, bash %d):\n%s", grep, read, bash, build.SystemPrompt)
	}
}

// buildToolOrderRuntime runs the print-mode startup build with the given extra arguments and returns the finished build.
func buildToolOrderRuntime(t *testing.T, args ...string) *cliBuild {
	t.Helper()
	home := t.TempDir()
	agentDir := home + "/agent"
	cwd := t.TempDir()
	t.Setenv("PIG_HOME", home)
	t.Setenv("PIG_CODING_AGENT_DIR", agentDir)
	t.Setenv("PIG_TEST_FAUX", "1")
	flags := parseArgs(append([]string{"--model", "test-faux/faux-1", "--print"}, args...))
	settings := codingagent.NewSettingsManager(cwd, agentDir)
	builder := &cliRuntimeBuilder{
		mode: processAppMode(flags), flags: flags, agentDir: agentDir, launchCWD: cwd,
		settingsManager: settings, settingsDiagnostics: codingagent.CollectSettingsDiagnostics(settings),
		startupUIOptions: startupUIOptions(flags, false, cwd, agentDir, settings),
		trustStore:       codingagent.NewProjectTrustStore(agentDir), trustByCWD: map[string]bool{},
		stageExtensionSDKs: func() error { return nil },
	}
	build, err := builder.buildResources(t.Context(), cliBuildInput{CWD: cwd})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if build.Host != nil {
			build.Host.Shutdown("test")
		}
		build.Services.Close()
	})
	manager, err := coding.NewInMemorySessionManager(cwd)
	if err != nil {
		t.Fatal(err)
	}
	if err := builder.buildSession(t.Context(), build, cliBuildInput{CWD: cwd, Manager: manager}); err != nil {
		t.Fatal(err)
	}
	return build
}

// toolOrderAPIs are the provider shapes whose requests the tool order tests read.
var toolOrderAPIs = []struct {
	name     string
	provider func(*testing.T) *scopeProvider
}{
	{"openai-completions", newScopeProvider},
	{"anthropic-messages", newAnthropicScopeProvider},
}

// toolOrderFixture writes a Stock PiG home whose models.json points the fake model at provider with api, and an
// extension, scoped.mjs, that registers scoped_tool. It returns the home and the extension's directory.
func toolOrderFixture(t *testing.T, provider *scopeProvider, api string) (home, dir string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, dir = filepath.Join(root, "home"), filepath.Join(root, "work")
	writeStartupFixtureFile(t, filepath.Join(home, "agent", "models.json"), fmt.Sprintf(`{"providers":{"fake":{"baseUrl":%q,"api":%q,"apiKey":"synthetic-test-key","models":[{"id":"fake","name":"Fake","reasoning":false,"input":["text"],"contextWindow":128000,"maxTokens":1024,"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0}}]}}}`, provider.url, api))
	writeStartupFixtureFile(t, filepath.Join(dir, "scoped.mjs"), `export default function (pi) {
  pi.registerTool({ name: "scoped_tool", label: "Scoped", description: "scoped", parameters: { type: "object", properties: {} }, execute: async () => ({ content: [{ type: "text", text: "ok" }] }) });
}
`)
	return home, dir
}
