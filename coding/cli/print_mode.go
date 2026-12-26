package cli

import (
	"context"
	"fmt"
	"io"
	"sync/atomic"
	"syscall"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// ─── Print Mode ───────────────────────────────────────────────────────────────

// errPrintModeHandled signals that runPrintMode already wrote the error to
// stderr in the upstream format (no "error: " prefix). The caller should
// os.Exit(1) without re-printing.
var errPrintModeHandled = fmt.Errorf("print mode: error already written")

// signalExitError reports that print mode stopped because the process received
// a termination signal rather than because the run failed.
//
// Upstream's print mode disposes its runtime and then exits 128+signum
// (`process.exit(signal === "SIGHUP" ? 129 : 143)`), and leaves SIGINT to
// Node's default handler, which terminates by signal. Callers therefore distinguish "a
// timeout or supervisor killed the run" from "the run failed" by exit code, so
// pig must report the same codes and must not print an internal cancellation
// error. The handler disposes the runtime as upstream's does and exits; a signal
// that is not a syscall.Signal returns this error to the caller instead.
type signalExitError struct {
	signal syscall.Signal
}

// receivedTerminationSignal records the termination signal that stopped this
// process, if any. It is set by the process-wide SIGTERM handler in main and by
// print mode's own handler, so a signal arriving before print mode starts (for
// example while extensions are still loading) reports the same exit code as one
// arriving mid-run.
var receivedTerminationSignal atomic.Int32

// repeatedTerminationSignal is the signal that repeated while print mode was disposing, if any. print-mode.ts gives each signal its own
// handler, which exits with that signal's code (143 for SIGTERM, 129 for SIGHUP), so the repeat decides the code: it is set before
// anything the repeat does can end the extension processes and so complete the disposal the first signal waits for.
var repeatedTerminationSignal atomic.Int32

// printModeRuntime is what main resolved for the print-mode session: the
// runtime services and extensions, and the options the session starts with.
type printModeRuntime struct {
	Services   *coding.AgentSessionServices
	Extensions []extension.Extension
	Bridge     *subprocess.UIBridge
	// Host is the extension host Bridge belongs to, if any.
	Host        *subprocess.Host
	Runtime     *extension.ExtensionRuntime
	Session     coding.SessionStartOptions
	ResumePath  string
	SessionName string
	// Diagnostics are the build's diagnostics (cliBuild.runtimeDiagnostics), the model fallback message included as a warning: the Runtime holds them for the mode to report once.
	Diagnostics []codingagent.AgentSessionRuntimeDiagnostic
	// ModelFallbackMessage is the build model fallback message (cliBuild.ModelFallbackMessage); the Runtime reports it as ModelFallbackMessage().
	ModelFallbackMessage string
	// ToolRegistryAllowed and ToolRegistryExcluded bound the tool registry
	// pi.getAllTools() reports (see toolRegistryFilters).
	ToolRegistryAllowed  map[string]struct{}
	ToolRegistryExcluded map[string]struct{}
	// Rebuild constructs these inputs again for a replacement Session's destination cwd, as Pi's createRuntime does on every replacement. Without it a replacement fails.
	Rebuild func(ctx context.Context, options coding.CreateAgentSessionRuntimeOptions) (printModeRuntime, error)
	// Invalidate makes the extension host reject later calls of a replaced Session's extension processes.
	Invalidate func(message string)
	// Release retires the extension host and services of a replaced Session.
	Release func(reason string)
}

// printModeOptions mirrors upstream PrintModeOptions (print-mode.ts).
type printModeOptions struct {
	// Mode is "text" for the final response only, "json" for all events.
	Mode string
	// Messages are sent one by one after the initial message.
	Messages []string
	// InitialMessage is the first message to send (may contain @file content).
	InitialMessage string
	// InitialImages are attached to the initial message.
	InitialImages []ai.ImageContent

	// stdout and stderr default to the process's raw stdout and stderr.
	stdout io.Writer
	stderr io.Writer
	// ownOutput is a fused member's clihook.Result.OwnPrintOutput: the member writes the run's stdout and the words of a failed run's stderr line.
	ownOutput bool
	// convertEvent defaults to rpcAgentEvent, upstream's toJsonEvent.
	convertEvent func(agent.AgentEvent) ([]any, error)
	// toolRegistryAllowed and toolRegistryExcluded bound the tool registry pi.getAllTools() reports (see toolRegistryFilters); startPrintMode takes them from the command line.
	toolRegistryAllowed  map[string]struct{}
	toolRegistryExcluded map[string]struct{}
}

// printExtensionErrorListener writes each extension error to w. Mirrors
// upstream print-mode.ts onError: console.error(`Extension error
// (${err.extensionPath}): ${err.error}`), in both text and json modes.
// disposedWriter drops writes once a termination signal has disposed the runtime: upstream has exited by then.
type disposedWriter struct {
	w        io.Writer
	disposed *atomic.Bool
}
