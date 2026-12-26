//go:build unix

package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// nodeRuntimeEnvName is the environment variable the host sets in every Node runtime process it starts, an isolated process and a packed cell alike (terminal_capabilities_env.go withNodeRuntimeEnv, D26). It identifies a Node runtime process by what the host promises about it. The command line does not: Node starts the runtime through the host's bootstrap entry file (node-cli.mjs, node-cell.mjs) and the argument list holds no loader, so no word of it is a contract of the runtime.
const nodeRuntimeEnvName = "PIG_PRODUCT_VERSION"

// nodeRuntimeChildren counts the Node runtime processes the pig process at pid runs: its children whose environment holds nodeRuntimeEnvName. Only Linux exposes the process tree and a child's environment (/proc/<pid>/children, /proc/<pid>/environ) without another tool, so the caller skips the count on macOS; Windows has no unix build. The children of every thread count, because Go starts a process from any thread.
func nodeRuntimeChildren(t *testing.T, pid int) int {
	t.Helper()
	tasks, err := filepath.Glob(filepath.Join("/proc", strconv.Itoa(pid), "task", "*", "children"))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, task := range tasks {
		children, err := os.ReadFile(task)
		if err != nil {
			continue
		}
		for child := range strings.FieldsSeq(string(children)) {
			environ, err := os.ReadFile(filepath.Join("/proc", child, "environ"))
			if err == nil && hasEnvEntry(string(environ), nodeRuntimeEnvName) {
				count++
			}
		}
	}
	return count
}

// hasEnvEntry reports whether environ, a /proc/<pid>/environ block of NUL-ended NAME=value entries, sets name.
func hasEnvEntry(environ, name string) bool {
	for entry := range strings.SplitSeq(environ, "\x00") {
		if strings.HasPrefix(entry, name+"=") {
			return true
		}
	}
	return false
}

// runQuarantinedCommand loads rpc-shutdown.mjs, whose quit session_shutdown handler never settles, and rpc-shutdown-quarantine.mjs, sends the commands with the ids c, c1, c2, ... and ends stdin. Under pig the second extension crashed the shared Node process once, so the host runs it in a Node process of its own (node_recovery.go recoverNodeProcess, cell_plan.go PlanCells); Pi runs both in one process.
func runQuarantinedCommand(t *testing.T, start func(t *testing.T, extraEnv ...string) (*rpcProcess, string), pig bool, commands ...string) ([]rpcRecord, []string) {
	t.Helper()
	p, report := start(t, "RPC_SHUTDOWN_BLOCK_QUIT=1", rpcShutdownQuarantinedExtension)
	awaitReady(p)
	if pig {
		// The crash restarts the healthy members and the quarantined extension apart. The host announces neither on stdout.
		p.sendJSON(map[string]any{"id": "crash", "type": "prompt", "message": "/qcrash"})
		p.await("crash response", func(r rpcRecord) bool { return r["id"] == "crash" && r["type"] == "response" })
		waitForRPCShutdownReport(t, p, report, "qloaded", 2)
		waitForRPCActivated(t, p, report)
	}
	if pig && runtime.GOOS == "linux" {
		if got := nodeRuntimeChildren(t, p.cmd.Process.Pid); got != 2 {
			t.Fatalf("pig runs %d Node runtime processes, want the quit handler's and the quarantined extension's\n%s", got, p.stderr.String())
		}
	}
	for i, command := range commands {
		id := "c"
		if i > 0 {
			id += strconv.Itoa(i)
		}
		p.sendJSON(map[string]any{"id": id, "type": "prompt", "message": command})
	}
	p.closeInput()
	out := drainRPCOutput(p)
	status := waitForRPCTermination(t, p)
	if !status.Exited() || status.ExitStatus() != 0 {
		t.Fatalf("wait status = %v, want exit 0\n%s", status, p.stderr.String())
	}
	return out, readRPCShutdownReport(t, report)
}

// waitForRPCActivated sends /uiping and /qping until both extensions have recorded that their runtime is in RPC mode, which the host sets when it activates the runtime. A restarted Node process serves commands before the host activates it, and a command it serves earlier runs without its RPC invocation acknowledgment; the host lists the commands from before the crash and runs an unknown one as an ordinary prompt, so only the extensions' own records prove that each runtime is activated.
func waitForRPCActivated(t *testing.T, p *rpcProcess, report string) {
	t.Helper()
	deadline := time.Now().Add(p.budget)
	for i := 0; ; i++ {
		for _, command := range []string{"uiping", "qping"} {
			id := command + strconv.Itoa(i)
			p.sendJSON(map[string]any{"id": id, "type": "prompt", "message": "/" + command})
			p.await(command+" response", func(r rpcRecord) bool { return r["id"] == id && r["type"] == "response" })
		}
		entries := readRPCShutdownReport(t, report)
		if slices.Contains(entries, "uiping:rpc") && slices.Contains(entries, "qping:rpc") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the restarted runtimes were never activated: %v\n%s", entries, p.stderr.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// waitForRPCShutdownReport waits until the extension has recorded name at least count times. The host restarts a crashed Node process on its own schedule and announces nothing on stdout, so the report file is the only observation.
func waitForRPCShutdownReport(t *testing.T, p *rpcProcess, report, name string, count int) {
	t.Helper()
	deadline := time.Now().Add(p.budget)
	for {
		n := 0
		for _, entry := range readRPCShutdownReport(t, report) {
			if entry == name {
				n++
			}
		}
		if n >= count {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the extension recorded %q %d times, want %d\n%s", name, n, count, p.stderr.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func withoutReady(out []rpcRecord) []rpcRecord {
	kept := out[:0:0]
	for _, r := range out {
		if r["id"] != "ready" {
			kept = append(kept, r)
		}
	}
	return kept
}
