package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/piglet"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// introspectionFixture is a user config root with one ambient skill and a project that holds an extension, a skill, a prompt, a
// theme and settings, as the self-inspection review built it.
type introspectionFixture struct {
	root, agentDir, cwd string
}

func newIntrospectionFixture(t *testing.T) introspectionFixture {
	t.Helper()
	root := t.TempDir()
	f := introspectionFixture{root: root, agentDir: filepath.Join(root, "agent"), cwd: filepath.Join(root, "workspace")}
	t.Setenv("PIG_HOME", root)
	t.Setenv("PIG_CODING_AGENT_DIR", f.agentDir)
	t.Setenv("HOME", root)
	t.Setenv(piglet.ActiveSourceEnv, "")
	t.Chdir(mustMkdirAll(t, f.cwd))
	writeResourceFixture(t, filepath.Join(f.agentDir, "skills", "gskill", "SKILL.md"), "---\nname: gskill\ndescription: user skill\n---\nbody\n")
	project := filepath.Join(f.cwd, ".pig")
	writeResourceFixture(t, filepath.Join(project, "extensions", "proj.js"), "export default function () {}\n")
	writeResourceFixture(t, filepath.Join(project, "skills", "myskill", "SKILL.md"), "---\nname: myskill\ndescription: project skill\n---\nbody\n")
	writeResourceFixture(t, filepath.Join(project, "prompts", "pp.md"), "project prompt\n")
	writeThemeFixture(t, filepath.Join(project, "themes", "pt.json"), func(map[string]any) {})
	return f
}

func mustMkdirAll(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func (f introspectionFixture) setTrust(t *testing.T, trusted bool) {
	t.Helper()
	if err := codingagent.NewProjectTrustStore(f.agentDir).Set(f.cwd, &trusted); err != nil {
		t.Fatal(err)
	}
}

func statusItem(t *testing.T, status statusOutput, kind, name string) statusResourceItem {
	t.Helper()
	for _, item := range status.Resources.Items {
		if item.Kind == kind && item.Name == name {
			return item
		}
	}
	t.Fatalf("no %s %q in %#v", kind, name, status.Resources.Items)
	return statusResourceItem{}
}

const benchModelsJSON = `{"providers":{"bench":{"baseUrl":"http://127.0.0.1:1/v1","api":"openai-completions","apiKey":"synthetic-test-key","models":[` +
	`{"id":"bench-1","name":"Bench 1","reasoning":false,"input":["text"],"contextWindow":128000,"maxTokens":1024,"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0}},` +
	`{"id":"bench-2","name":"Bench 2","reasoning":false,"input":["text"],"contextWindow":128000,"maxTokens":1024,"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0}}]}}}`

func defaultModelSection(t *testing.T, out string) string {
	t.Helper()
	_, section, ok := strings.Cut(out, "\ndefault model\n")
	if !ok {
		t.Fatalf("no default model section in:\n%s", out)
	}
	section, _, _ = strings.Cut(section, "\nenvironment\n")
	return section
}

func newBenchFixture(t *testing.T, globalSettings, projectSettings string) introspectionFixture {
	t.Helper()
	f := newIntrospectionFixture(t)
	for _, key := range []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY", "GROQ_API_KEY", "CEREBRAS_API_KEY"} {
		t.Setenv(key, "")
	}
	writeResourceFixture(t, filepath.Join(f.agentDir, "models.json"), benchModelsJSON)
	writeResourceFixture(t, filepath.Join(f.agentDir, "settings.json"), globalSettings)
	writeResourceFixture(t, filepath.Join(f.cwd, ".pig", "settings.json"), projectSettings)
	return f
}

func TestDefaultModelResolutionDoesNotSplitAProviderPrefix(t *testing.T) {
	f := newBenchFixture(t, `{"defaultProvider":"bench","defaultModel":"bench/bench-2"}`, `{}`)
	services := testServices(t, f.agentDir)
	defer services.Close()
	runtime := services.ModelRuntime()
	selected, err := findInitialModel(newLazyStartupModelRuntime(runtime.RuntimeModels, runtime.HasConfiguredAuth, runtime.AvailableRuntimeModels), "bench", "bench/bench-2")
	if err != nil || selected == nil || selected.ID != "bench-1" {
		t.Fatalf("selected = %#v, err = %v: Pi does not split a provider prefix, so startup falls back to the first model", selected, err)
	}
}

// runtime.Caller reports the trimpath name, not the source directory.
var packageDirectory = func() string {
	directory, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return directory
}()

func writeThemeFixture(t *testing.T, path string, mutate func(colors map[string]any)) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(packageDirectory, "..", "..", "tui", "theme_dark.json"))
	if err != nil {
		t.Fatal(err)
	}
	var theme map[string]any
	if err := json.Unmarshal(data, &theme); err != nil {
		t.Fatal(err)
	}
	mutate(theme["colors"].(map[string]any))
	data, err = json.Marshal(theme)
	if err != nil {
		t.Fatal(err)
	}
	writeResourceFixture(t, path, string(data))
}
