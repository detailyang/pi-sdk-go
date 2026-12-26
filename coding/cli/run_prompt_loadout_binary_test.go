//go:build !pig_strip_mcp

package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/coding/pigversion"
)

// runPromptFixture is the home, the project with its AGENTS.md, the user skill, the scripted OpenAI-compatible model and the Node extension that one comparison of the real binary with the pinned Pi runs on. Each implementation gets its own fixture.
type runPromptFixture struct {
	home, cwd, agentDir, sessionDir, probeDir, extension string
	chat                                                 *scriptedChatServer
}

func newRunPromptFixture(t *testing.T, replies int) *runPromptFixture {
	t.Helper()
	f := &runPromptFixture{home: t.TempDir(), cwd: t.TempDir(), sessionDir: t.TempDir(), probeDir: t.TempDir()}
	f.agentDir = filepath.Join(f.home, "pig")
	f.extension = filepath.Join(f.cwd, "options.mjs")
	steps := make([]chatStep, replies)
	for i := range steps {
		steps[i] = chatText("done")
	}
	f.chat = startScriptedChatServer(t, steps...)
	models, _ := json.Marshal(map[string]any{"providers": map[string]any{"fixture": map[string]any{
		"api": "openai-completions", "baseUrl": f.chat.URL, "apiKey": "fixture",
		"models": []any{map[string]any{"id": "test", "name": "Test", "contextWindow": 100000, "maxTokens": 4096}},
	}}})
	// An existing settings.json skips the first-time setup dialog (D88) in interactive mode.
	f.write(t, filepath.Join(f.agentDir, "settings.json"), `{"radiusIntroShown":true}`)
	f.write(t, filepath.Join(f.agentDir, "models.json"), string(models))
	f.write(t, filepath.Join(f.cwd, "AGENTS.md"), "BASE-CONTEXT-MARK")
	f.skill(t, "demo", "DEMO-SKILL-MARK")
	return f
}

func (f *runPromptFixture) write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f *runPromptFixture) skill(t *testing.T, name, description string) {
	t.Helper()
	f.write(t, filepath.Join(f.agentDir, "skills", name, "SKILL.md"), "---\nname: "+name+"\ndescription: "+description+"\n---\nbody\n")
}

// command is the real binary, or the pinned Pi for impl "pi", started in the project with the fixture's model, session directory, extension and an appended BASE-APPEND-MARK.
func (f *runPromptFixture) command(t *testing.T, impl, binary string, extra ...string) *exec.Cmd {
	t.Helper()
	args := append([]string{"--model", "fixture/test", "--no-prompt-templates", "--session-dir", f.sessionDir, "--append-system-prompt", "BASE-APPEND-MARK", "-e", f.extension}, extra...)
	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Env = append(os.Environ(), "HOME="+f.home, "PIG_HOME="+filepath.Join(f.home, ".pig"), "PIG_CODING_AGENT_DIR="+f.agentDir, "PIG_OFFLINE=1", "PI_SKIP_VERSION_CHECK=1", "RUN_PROMPT_PROBE_DIR="+f.probeDir)
	if impl == "pi" {
		cmd = exec.CommandContext(t.Context(), "node", append([]string{pinnedPiCLI(t)}, args...)...)
		cmd.Env = append(os.Environ(), "HOME="+f.home, "PI_CODING_AGENT_DIR="+f.agentDir, "PI_OFFLINE=1", "PI_SKIP_VERSION_CHECK=1", "RUN_PROMPT_PROBE_DIR="+f.probeDir)
	}
	cmd.Dir = f.cwd
	return cmd
}

// probed reports whether the extension has written the probe name.
func (f *runPromptFixture) probed(name string) bool {
	_, err := os.Stat(filepath.Join(f.probeDir, name))
	return err == nil
}

// probes lists the probes the extension has written.
func (f *runPromptFixture) probes() []string {
	entries, _ := os.ReadDir(f.probeDir)
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	return names
}

func (f *runPromptFixture) probe(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.probeDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// pinnedPiCLI is the command line of the pinned Pi in the SDK's node_modules, the Pi the other comparisons of this package run.
func pinnedPiCLI(t *testing.T) string {
	t.Helper()
	piRoot, err := filepath.Abs("../../extensions/sdk-ts/node_modules/@earendil-works/pi-coding-agent")
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := os.ReadFile(filepath.Join(piRoot, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct{ Version string }
	if err := json.Unmarshal(metadata, &pkg); err != nil || pkg.Version != pigversion.UpstreamPackageVersion {
		t.Fatalf("Pi version = %q, %v", pkg.Version, err)
	}
	return filepath.Join(piRoot, "dist", "cli.js")
}

// checkPromptMarks reports every mark of want that text lacks and every mark of absent that it keeps.
func checkPromptMarks(t *testing.T, what, text string, want, absent []string) {
	t.Helper()
	for _, mark := range want {
		if !strings.Contains(text, mark) {
			t.Errorf("%s lacks %q:\n%s", what, mark, text)
		}
	}
	for _, mark := range absent {
		if strings.Contains(text, mark) {
			t.Errorf("%s keeps %q:\n%s", what, mark, text)
		}
	}
}

const (
	skillReaderBash = "Use bash to load a skill's file"
	skillReaderRead = "Use the read tool to load a skill's file"
)

// promptProbeExtension is a Node extension that writes what ctx.getSystemPrompt() returns to the probe directory: at the first turn of a run as <tag>-turn, once the run has settled as <tag>-settled, and for the command /probe <name> as <name>. A reload makes the tag "reloaded" and writes the empty probe reloaded: Pi imports an unchanged module path once, so the instance a reload starts is told apart by its session_start, not by new source. handler is the body of its before_agent_start handler.
func promptProbeExtension(tag, handler string) string {
	return `import { readFileSync, renameSync, writeFileSync } from "node:fs";
import { join } from "node:path";
const probe = (name, text) => {
	const file = join(process.env.RUN_PROMPT_PROBE_DIR, name);
	writeFileSync(file + ".tmp", text);
	renameSync(file + ".tmp", file);
};
const mark = () => readFileSync(join(process.env.RUN_PROMPT_PROBE_DIR, "handler-mark"), "utf8");
export default function (pi) {
	let tag = "` + tag + `";
	pi.registerCommand("probe", { description: "writes the system prompt", handler: async (args, ctx) => probe(args.trim(), ctx.getSystemPrompt()) });
	pi.on("session_start", (event) => { if (event.reason === "reload") { tag = "reloaded"; probe("reloaded", ""); } });
	pi.on("turn_start", (_event, ctx) => probe(tag + "-turn", ctx.getSystemPrompt()));
	pi.on("agent_settled", (_event, ctx) => probe(tag + "-settled", ctx.getSystemPrompt()));
	pi.on("before_agent_start", (event) => { ` + handler + ` });
}
`
}
