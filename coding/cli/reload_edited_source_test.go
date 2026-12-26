package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// reloadSourceProbe is one extension whose factory logs the version its helper source file defines and whose /rl command awaits the reload. entry is the path that -e names and version the file the test edits, both relative to the probe directory; build is the longest a cold build of the probe may take.
type reloadSourceProbe struct {
	name    string
	files   map[string]string
	entry   string
	version string
	build   time.Duration
}

func reloadSourceProbes(t *testing.T) []reloadSourceProbe {
	t.Helper()
	rustSDK, err := filepath.Abs(filepath.Join("..", "..", "extensions", "sdk-rs"))
	if err != nil {
		t.Fatal(err)
	}
	return []reloadSourceProbe{{
		name: "node-ts",
		files: map[string]string{
			"probe.ts":   "import { appendFileSync } from \"node:fs\";\nimport { VERSION } from \"./version\";\nexport default function (pi: any) {\n  appendFileSync(process.env.RELOAD_PROBE_LOG!, \"factory:\" + VERSION + \"\\n\");\n  pi.registerCommand(\"rl\", { description: \"Reload\", handler: async (_args: string, ctx: any) => { await ctx.reload(); } });\n}\n",
			"version.ts": "export const VERSION = \"v1\";\n",
		},
		entry:   "probe.ts",
		version: "version.ts",
	}, {
		name: "node-mjs",
		files: map[string]string{
			"probe.mjs":   "import { appendFileSync } from \"node:fs\";\nimport { VERSION } from \"./version.mjs\";\nexport default function (pi) {\n  appendFileSync(process.env.RELOAD_PROBE_LOG, \"factory:\" + VERSION + \"\\n\");\n  pi.registerCommand(\"rl\", { description: \"Reload\", handler: async (_args, ctx) => { await ctx.reload(); } });\n}\n",
			"version.mjs": "export const VERSION = \"v1\";\n",
		},
		entry:   "probe.mjs",
		version: "version.mjs",
	},
		{
			name: "python",
			files: map[string]string{
				"reload_probe.py":         "import os\n\nimport pig_sdk\nfrom reload_probe_version import VERSION\n\n\ndef new_extension() -> pig_sdk.Extension:\n    ext = pig_sdk.Extension(\"reload_probe\")\n    with open(os.environ[\"RELOAD_PROBE_LOG\"], \"a\", newline=\"\") as log:\n        log.write(\"factory:\" + VERSION + \"\\n\")\n    ext.command(\"rl\", \"Reload\", lambda ctx, args: ctx.reload())\n    return ext\n",
				"reload_probe_version.py": "VERSION = \"v1\"\n",
			},
			entry:   "reload_probe.py",
			version: "reload_probe_version.py",
		},
		{
			name: "go",
			files: map[string]string{
				"reloadprobego/go.mod":       "module example.test/reloadprobego\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.0.0\n",
				"reloadprobego/extension.go": "package reloadprobego\n\nimport (\n\t\"os\"\n\n\tsdk \"github.com/Pi-in-Go/PiG/extensions/sdk\"\n)\n\nfunc Extension() *sdk.Extension {\n\tif file, err := os.OpenFile(os.Getenv(\"RELOAD_PROBE_LOG\"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {\n\t\t_, _ = file.WriteString(\"factory:\" + Version + \"\\n\")\n\t\t_ = file.Close()\n\t}\n\te := sdk.New(\"reloadprobego\")\n\te.Command(\"rl\", \"Reload\", func(ctx sdk.Context, _ string) error { return ctx.Reload() })\n\treturn e\n}\n",
				"reloadprobego/version.go":   "package reloadprobego\n\nconst Version = \"v1\"\n",
			},
			entry:   "reloadprobego",
			version: "reloadprobego/version.go",
		},
		{
			name: "rust",
			files: map[string]string{
				"reload_probe_rs/Cargo.toml":     "[package]\nname = \"reload_probe_rs\"\nversion = \"0.0.0\"\nedition = \"2024\"\n\n[dependencies]\npig-sdk = { path = " + strconv.Quote(filepath.ToSlash(rustSDK)) + " }\n",
				"reload_probe_rs/src/lib.rs":     "use pig_sdk::{CommandResult, Extension};\nuse std::io::Write;\n\nmod version;\n\npub fn new_extension() -> Extension {\n    if let Ok(mut log) = std::fs::OpenOptions::new().create(true).append(true).open(std::env::var(\"RELOAD_PROBE_LOG\").unwrap_or_default()) {\n        let _ = writeln!(log, \"factory:{}\", version::VERSION);\n    }\n    let mut ext = Extension::new(\"reload_probe_rs\");\n    ext.command(\"rl\", \"Reload\", |ctx, _| match ctx.reload() {\n        Ok(()) => CommandResult::Ok,\n        Err(error) => CommandResult::Error(error.to_string()),\n    });\n    ext\n}\n",
				"reload_probe_rs/src/version.rs": "pub const VERSION: &str = \"v1\";\n",
			},
			entry:   "reload_probe_rs",
			version: "reload_probe_rs/src/version.rs",
			// A cold build compiles the SDK crate and its dependencies.
			build: 10 * time.Minute,
		}}
}

// probeWait is the hang bound for a probe whose cold build may take up to build: the test budget, or build when that is longer, capped below the test's deadline as the budget is.
func probeWait(t *testing.T, build time.Duration) time.Duration {
	t.Helper()
	wait := testbudget.Wait(t)
	if build <= wait {
		return wait
	}
	deadline, hasDeadline := t.Deadline()
	capped, err := testbudget.Resolve(strconv.FormatInt(int64(build/time.Second), 10), time.Until(deadline), hasDeadline)
	if err != nil {
		t.Fatal(err)
	}
	return capped
}

// awaitReloadLog waits up to wait until the probe log holds line.
func awaitReloadLog(t *testing.T, logPath, line string, wait time.Duration) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for !strings.Contains(string(mustReadFile(logPath)), line) {
		if time.Now().After(deadline) {
			t.Fatalf("the probe never logged %q; log:\n%s", line, mustReadFile(logPath))
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// rustHome is key=<value> for a cargo or rustup home: the environment's, or the default under the real home, for a test that
// passes a fresh HOME.
func rustHome(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return key + "=" + value
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return key + "="
	}
	return key + "=" + filepath.Join(home, fallback)
}
