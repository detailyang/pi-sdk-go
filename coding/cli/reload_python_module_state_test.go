package cli

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// pythonModuleStateProbeSource is a Python extension whose factory logs the versions its helper modules define, joined by "+", the number of factory calls its module has seen and its process. Each probe writes its own log, because the probes' factories run on concurrent threads of one process.
const pythonModuleStateProbeSource = `import os

import pig_sdk
IMPORTS
calls = 0


def new_extension() -> pig_sdk.Extension:
    global calls
    calls += 1
    ext = pig_sdk.Extension("NAME")
    with open(os.path.join(os.environ["RELOAD_PROBE_LOG"], "NAME.log"), "a", newline="") as log:
        log.write("NAME:" + VERSIONS + ":" + str(calls) + ":" + str(os.getpid()) + "\n")
COMMAND    return ext
`

func pythonModuleStateProbe(name string, command bool, helpers ...string) string {
	register := ""
	if command {
		register = "    ext.command(\"rl\", \"Reload\", lambda ctx, args: ctx.reload())\n"
	}
	var imports strings.Builder
	versions := make([]string, len(helpers))
	for i, helper := range helpers {
		fmt.Fprintf(&imports, "import %s\n", helper)
		versions[i] = helper + ".VERSION"
	}
	return strings.NewReplacer("NAME", name, "IMPORTS", imports.String(), "VERSIONS", strings.Join(versions, ` + "+" + `), "COMMAND", register).Replace(pythonModuleStateProbeSource)
}

// awaitPythonProbeLines waits up to wait until the log at logPath holds count lines and returns them.
func awaitPythonProbeLines(t *testing.T, logPath string, count int, wait time.Duration) []string {
	t.Helper()
	deadline := time.Now().Add(wait)
	for {
		text := strings.TrimRight(string(mustReadFile(logPath)), "\n")
		lines := strings.Split(text, "\n")
		if text != "" && len(lines) >= count {
			return lines
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s holds %d lines, want %d:\n%s", logPath, len(lines), count, text)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func splitPythonProbeLine(t *testing.T, line, probe string) (version, calls, pid string) {
	t.Helper()
	fields := strings.Split(line, ":")
	if len(fields) != 4 || fields[0] != probe {
		t.Fatalf("%s logged %q, want name:version:calls:pid", probe, line)
	}
	return fields[1], fields[2], fields[3]
}

func pythonProbeLogs(logDir string, probes []string) string {
	var b strings.Builder
	for _, probe := range probes {
		fmt.Fprintf(&b, "%s.log:\n%s", probe, mustReadFile(filepath.Join(logDir, probe+".log")))
	}
	return b.String()
}

func valueOrNone(edit string) string {
	if edit == "" {
		return "no edit"
	}
	return "edited " + edit
}
