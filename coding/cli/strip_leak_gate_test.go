package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// The strip leak gate of the CLI surfaces, the half of internal/codingagent's TestStripLeakGate that needs cmd/pig. It
// takes its cases from the generated strip ID table (pigstrip.Lists, pigstrip.Known) and the names from leakgate's
// tables, so a new ID is covered without an edit here. The in-process surfaces record a runtime strip of each ID in
// pigstrip, as `pig` does for an active Piglet; the session surfaces run `pig --mode rpc --piglet` with a Piglet that
// strips the ID; the stripped-Binary surfaces run cmd/pig built with every strip build tag.
//
// Pi's getCommands and RPC get_commands list no built-in slash command, so the interactive gate covers those; the
// session gate covers the command IDs those surfaces do list: the Piglet extension's /piglet, which any session with an
// active Piglet shows. RPC commands of stripped slash commands stay (D92 decision #11).
//
// pig additive (D92): Stock PiG strips nothing, so every surface here is Pi's.

// cliLeakSurface renders one CLI surface as plain text. lists names the strip lists whose IDs the surface can show.
type cliLeakSurface struct {
	name   string
	lists  []string
	render func(t *testing.T) string
}

// cliLeakIncidental are lines of a surface that name an ID in another sense. Pi's system prompt says "read" as a verb
// in its docs section and names ls, grep and find as shell commands in the bash tool's line and, when bash is the only
// file tool left, in its bash guideline; --help's edit row says "find/replace".
var cliLeakIncidental = map[string][]string{
	"--help": {
		// The example session path is a file name, not the /session command.
		"~/.pig/agent/sessions/--path--/session.jsonl",
		"Edit files with find/replace",
	},
	"system prompt": {
		"- bash: Execute bash commands (ls, grep, find, etc.)",
		"- Use bash for file operations like ls, rg, find",
		"PiG documentation (read only when the user asks",
		"read the relevant docs and examples in full",
	},
}

// modelProviders keeps the provider column of a model listing: a model ID such as amazon-bedrock's
// mistral.devstral-2-123b names the model's maker, not a provider.
func modelProviders(listing string) string {
	var providers []string
	for line := range strings.SplitSeq(listing, "\n") {
		if provider, _, _ := strings.Cut(line, " "); provider != "" {
			providers = append(providers, provider)
		}
	}
	return strings.Join(providers, "\n")
}

// stripLeakProviderEnv authenticates the providers each stripped API owns, with Anthropic as the provider no strip
// removes.
var stripLeakProviderEnv = map[string]string{
	"ANTHROPIC_API_KEY": "x", "MISTRAL_API_KEY": "x", "GOOGLE_CLOUD_API_KEY": "x",
	"AWS_ACCESS_KEY_ID": "x", "AWS_SECRET_ACCESS_KEY": "y", "AWS_REGION": "us-east-1",
}

// writeStripLeakResources gives agentDir one skill, one prompt template and one theme, so the surfaces that list
// resources have one of each to leave out.
func writeStripLeakResources(t *testing.T, agentDir string) {
	t.Helper()
	files := map[string]string{
		"settings.json":                    "{}",
		"skills/skill-probe/SKILL.md":      "---\nname: skill-probe\ndescription: Probe skill\n---\nProbe.\n",
		"prompts/prompt-template-probe.md": "---\ndescription: Probe prompt\n---\nProbe.\n",
		"themes/themes-probe.json":         `{"name": "themes-probe", "vars": {}, "colors": {}}`,
	}
	for name, content := range files {
		path := filepath.Join(agentDir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// stripLeakSessionSurface names a surface a session reports: the probe extension's view of the extension API and the
// system prompt, and RPC responses.
type stripLeakSessionSurface struct {
	name  string
	lists []string
}

var stripLeakSessionSurfaces = []stripLeakSessionSurface{
	{name: "system prompt", lists: []string{pigstrip.ListTools, pigstrip.ListExtensions, pigstrip.ListFeatures}},
	{name: "getAllTools", lists: []string{pigstrip.ListTools, pigstrip.ListExtensions}},
	{name: "getCommands", lists: []string{pigstrip.ListCommands, pigstrip.ListExtensions, pigstrip.ListFeatures}},
	{name: "model registry", lists: []string{pigstrip.ListAPIs}},
	{name: "RPC get_commands", lists: []string{pigstrip.ListCommands, pigstrip.ListExtensions, pigstrip.ListFeatures}},
	{name: "RPC get_available_models", lists: []string{pigstrip.ListAPIs}},
}

// stripLeakProbe reports what the extension API shows: every command as the user types it (with its slash, as a strip
// ID names it), every registered tool with the first line of its description, every model of the registry, and the
// system prompt.
const stripLeakProbe = `export default function(pi) {
  pi.registerCommand("leak-dump", {description: "dump", handler: async (_args, ctx) => {
    ctx.ui.notify("LEAKDUMP:" + JSON.stringify({
      "getCommands": pi.getCommands().filter((c) => c.name !== "leak-dump").map((c) => ["/" + c.name, c.description ?? "", c.source, c.sourceInfo?.path ?? ""].join(" ")).join("\n"),
      "getAllTools": pi.getAllTools().map((t) => t.name + " " + (t.description ?? "").split("\n")[0]).join("\n"),
      "model registry": ctx.modelRegistry.getAll().map((m) => m.provider + " " + m.api).join("\n"),
      "system prompt": ctx.getSystemPrompt(),
    }));
  }});
}
`
