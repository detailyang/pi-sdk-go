//go:build !pig_strip_mcp

package cli

import (
	"slices"
	"strings"
)

// A Piglet's tool scope bounds the Session's tool registry, as `--tools` and `--exclude-tools` do (Pi's _isAllowedTool,
// agent-session.ts:1557-1561, 3571-3574; pig additive (D23)). A tool the Piglet hides is not only inactive: codemode cannot call it and
// tool_search cannot find it. The observation is the real binary in RPC mode against a scripted model and a stub stdio
// MCP server, with an isolated home, agent directory, working directory and session directory.

// pigletRegistryRun writes a Piglet with the given YAML extension entries (after the `scoped` extension, which registers
// the tools of scopedExtension) and runs RPC mode with the codemode and tool_search built-ins.
type pigletRegistryRun struct {
	entries string
	// scopedExtension is the source of the `scoped` extension; empty registers no tools. scopedTools is the YAML after its
	// origins, such as a `tools` list.
	scopedExtension string
	scopedTools     string
	// noExtensionsSection writes a Piglet with no `extensions:` section. withoutCodemode leaves `-e builtin:codemode` and
	// `-e builtin:tool-search` off the command line.
	noExtensionsSection bool
	withoutCodemode     bool
	trustProject        bool
	// projectConfig puts mcp.json in the project's config directory, which gives the project resources to trust.
	projectConfig bool
	servers       []mcpBinaryServer
	steps         []chatStep
	args          []string
}

// docsServer serves the tools a and b with the given exposure.
func docsServer(exposure string) mcpBinaryServer {
	return mcpBinaryServer{name: "docs", config: map[string]any{"exposure": exposure}, env: map[string]string{"MCP_FIXTURE_TOOLS": "a,b"}}
}

func codemodeCall(tool string) chatStep {
	return chatCall("codemode", map[string]any{"code": "return (await tools." + tool + `({ query: "q" })).content[0].text;`})
}

// codemodeCallJSON calls an extension tool and returns its whole result as JSON.
func codemodeCallJSON(tool string) chatStep {
	return chatCall("codemode", map[string]any{"code": "return JSON.stringify(await tools." + tool + "({}));"})
}

// resultsMention reports whether a tool result of the request mentions text.
func resultsMention(results []string, text string) bool {
	return slices.ContainsFunc(results, func(result string) bool { return strings.Contains(result, text) })
}

// missingMCPToolResult reports whether a codemode script result rejects tool as absent, whether its MCP server settled before the script started or finished connecting during the call.
func missingMCPToolResult(results []string, server, tool string) bool {
	return resultsMention(results, tool+" does not exist") ||
		resultsMention(results, `Tool "`+tool+`" is not available: `+server+` has no such tool`) // packages/coding-agent/src/core/radius-mcp.ts:1
}

// scopedToolsExtension registers three tools of the `scoped` extension for each exposure: the Piglet lists `shown_*` and
// hides `hidden_*`.
const scopedToolsExtension = `export default function (pi) {
  for (const exposure of ["codemode", "deferred"]) {
    for (const prefix of ["shown", "hidden"]) {
      const name = prefix + "_" + exposure;
      pi.registerTool({ name, label: name, description: "a " + name + " registry probe", exposure, parameters: { type: "object", properties: {} }, execute: async () => ({ content: [{ type: "text", text: "ran " + name }] }) });
    }
  }
  // codemode and tool_search are registered inactive; the model needs them declared to reach the tools above.
  pi.on("session_start", async () => {
    pi.setActiveTools([...new Set([...pi.getActiveTools(), "codemode", "tool_search"])]);
  });
}
`
