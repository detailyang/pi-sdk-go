package cli

// reloadNodeForms are the source forms of a Node extension, each as an entry that logs the VERSION its local helper module defines and a /rl
// command that awaits the reload. pi and pig are the versions the factory logs at the load and after an edit of the helper and /rl.
var reloadNodeForms = []struct {
	name    string
	files   map[string]string
	entry   string
	version string
	pi, pig string
}{
	{
		name: "ts",
		files: map[string]string{
			"probe.ts":   "import { appendFileSync } from \"node:fs\";\nimport { VERSION } from \"./version\";\nexport default function (pi: any) {\n  appendFileSync(process.env.RELOAD_PROBE_LOG!, \"factory:\" + VERSION + \"\\n\");\n  pi.registerCommand(\"rl\", { description: \"Reload\", handler: async (_args: string, ctx: any) => { await ctx.reload(); } });\n}\n",
			"version.ts": "export const VERSION = \"v1\";\n",
		},
		entry: "probe.ts", version: "version.ts",
		pi: "factory:v1\nfactory:v2", pig: "factory:v1\nfactory:v2",
	},
	{
		name: "mjs",
		files: map[string]string{
			"probe.mjs":   reloadNodeESMProbe("./version.mjs"),
			"version.mjs": "export const VERSION = \"v1\";\n",
		},
		entry: "probe.mjs", version: "version.mjs",
		pi: "factory:v1\nfactory:v1", pig: "factory:v1\nfactory:v2",
	},
	{
		name: "type-module-js",
		files: map[string]string{
			"package.json": `{"type":"module"}`,
			"probe.js":     reloadNodeESMProbe("./version.js"),
			"version.js":   "export const VERSION = \"v1\";\n",
		},
		entry: "probe.js", version: "version.js",
		pi: "factory:v1\nfactory:v1", pig: "factory:v1\nfactory:v2",
	},
	{
		name: "cjs",
		files: map[string]string{
			"probe.cjs":   reloadNodeCommonJSProbe("./version.cjs"),
			"version.cjs": "exports.VERSION = \"v1\";\n",
		},
		entry: "probe.cjs", version: "version.cjs",
		pi: "factory:v1\nfactory:v1", pig: "factory:v1\nfactory:v1",
	},
	{
		name: "commonjs-js",
		files: map[string]string{
			"probe.js":   reloadNodeCommonJSProbe("./version.js"),
			"version.js": "exports.VERSION = \"v1\";\n",
		},
		entry: "probe.js", version: "version.js",
		pi: "factory:v1\nfactory:v1", pig: "factory:v1\nfactory:v1",
	},
	{
		name:  "cjs-entry",
		files: map[string]string{"probe.cjs": reloadNodeCommonJSEntryProbe},
		entry: "probe.cjs", version: "probe.cjs",
		pi: "factory:v1\nfactory:v1", pig: "factory:v1\nfactory:v1",
	},
	{
		name:  "commonjs-js-entry",
		files: map[string]string{"probe.js": reloadNodeCommonJSEntryProbe},
		entry: "probe.js", version: "probe.js",
		pi: "factory:v1\nfactory:v1", pig: "factory:v1\nfactory:v1",
	},
}

func reloadNodeCommonJSProbe(version string) string {
	return "const { appendFileSync } = require(\"node:fs\");\nconst { VERSION } = require(\"" + version + "\");\nmodule.exports = function (pi) {\n  appendFileSync(process.env.RELOAD_PROBE_LOG, \"factory:\" + VERSION + \"\\n\");\n  pi.registerCommand(\"rl\", { description: \"Reload\", handler: async (_args, ctx) => { await ctx.reload(); } });\n};\n"
}

// reloadNodeCommonJSEntryProbe defines VERSION itself, so the edit is one of the entry.
const reloadNodeCommonJSEntryProbe = "const { appendFileSync } = require(\"node:fs\");\nconst VERSION = \"v1\";\nmodule.exports = function (pi) {\n  appendFileSync(process.env.RELOAD_PROBE_LOG, \"factory:\" + VERSION + \"\\n\");\n  pi.registerCommand(\"rl\", { description: \"Reload\", handler: async (_args, ctx) => { await ctx.reload(); } });\n};\n"

func reloadNodeESMProbe(version string) string {
	return "import { appendFileSync } from \"node:fs\";\nimport { VERSION } from \"" + version + "\";\nexport default function (pi) {\n  appendFileSync(process.env.RELOAD_PROBE_LOG, \"factory:\" + VERSION + \"\\n\");\n  pi.registerCommand(\"rl\", { description: \"Reload\", handler: async (_args, ctx) => { await ctx.reload(); } });\n}\n"
}
