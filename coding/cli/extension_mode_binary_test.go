//go:build linux

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Public issue #360: an extension's ctx.Mode() read "print" in the interactive TUI because the host never told the extension the run mode. Pi's ctx.mode is "tui" in the interactive UI and "rpc", "json" and "print" in those runs. These tests run the real binary in every mode with a real Go, Python and Rust extension and the Node fixture, each reporting its ctx mode from session_start.

const goModeProbeSource = `package goprobe

import (
	"os"

	sdk "github.com/Pi-in-Go/PiG/extensions/sdk"
)

func Extension() *sdk.Extension {
	ext := sdk.New("goprobe")
	ext.OnSessionStart(func(ctx sdk.Context, _ map[string]any) (any, error) {
		f, err := os.OpenFile(os.Getenv("MODE_REPORT"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		_, err = f.WriteString("go=" + ctx.Mode() + "\n")
		return nil, err
	})
	return ext
}
`

const pyModeProbeSource = `import os
import sys

sys.path.insert(0, os.environ["PIG_SDK_PY_ROOT"])
import pig_sdk


def new_extension() -> pig_sdk.Extension:
    ext = pig_sdk.Extension("pyprobe")

    def start(ctx, _event):
        with open(os.environ["MODE_REPORT"], "a") as report:
            report.write("py=" + ctx.mode + "\n")

    ext.on_event("session_start", start)
    return ext
`

const rsModeProbeSource = `use pig_sdk::Extension;
use std::io::Write;

pub fn new_extension() -> Extension {
    let mut ext = Extension::new("rsprobe");
    ext.on_event("session_start", |ctx, _data| {
        let mut report = std::fs::OpenOptions::new().append(true).create(true).open(std::env::var("MODE_REPORT").unwrap()).unwrap();
        let _ = writeln!(report, "rs={}", ctx.mode());
        None
    });
    ext
}
`

const nodeModeProbeSource = `import { appendFileSync } from "node:fs";

export default function (pi) {
  pi.on("session_start", (_event, ctx) => {
    appendFileSync(process.env.MODE_REPORT, "node=" + ctx.mode + "\n");
  });
}
`

// writeModeProbes writes each language's probe extension and returns their paths.
func writeModeProbes(t *testing.T) []string {
	t.Helper()
	var paths []string
	for _, language := range []string{"go", "py", "rs", "node"} {
		root := filepath.Join(t.TempDir(), language+"probe")
		if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
			t.Fatal(err)
		}
		write := func(name, content string) {
			if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		switch language {
		case "go":
			write("go.mod", fmt.Sprintf("module example.com/goprobe\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.3.0\n\nreplace github.com/Pi-in-Go/PiG/extensions/sdk => %s\n", filepath.Join(fixtureSourceRoot, "extensions", "sdk")))
			write("extension.go", goModeProbeSource)
		case "py":
			write("pyprobe.py", pyModeProbeSource)
		case "rs":
			write("Cargo.toml", fmt.Sprintf("[package]\nname = \"rsprobe\"\nversion = \"0.1.0\"\nedition = \"2024\"\npublish = false\n\n[dependencies]\npig-sdk = { path = %q }\n", filepath.Join(fixtureSourceRoot, "extensions", "sdk-rs")))
			write("src/lib.rs", rsModeProbeSource)
		case "node":
			write("nodeprobe.mjs", nodeModeProbeSource)
			root = filepath.Join(root, "nodeprobe.mjs")
		}
		paths = append(paths, root)
	}
	return paths
}

func modeProbeEnv(t *testing.T, report string, extra ...string) []string {
	t.Helper()
	home := t.TempDir()
	return append(append(os.Environ(), "PIG_HOME="+filepath.Join(home, ".pig"), "MODE_REPORT="+report), extra...)
}

func readModeReport(t *testing.T, report string) []string {
	t.Helper()
	data, err := os.ReadFile(report)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	slices.Sort(lines)
	return lines
}
