package cli

import (
	"os"
	"sync"
)

var (
	terminationShutdownMu   sync.Mutex
	terminationShutdownFunc func()
)

// setTerminationShutdownHook registers the shutdown to run when a termination
// signal arrives, before the root context is cancelled. Passing nil clears it.
//
// The root context owns the extension subprocesses, so cancelling it kills the
// processes that would otherwise receive session_shutdown. Emitting through
// this hook first is what lets extensions run cleanup on SIGTERM, matching
// upstream's shutdown({fromSignal: true}), which disposes the runtime before
// touching anything else.
func setTerminationShutdownHook(fn func()) {
	terminationShutdownMu.Lock()
	defer terminationShutdownMu.Unlock()
	terminationShutdownFunc = fn
}

var (
	terminationExitRecordOnce sync.Once
	terminationPreludeFunc    func()
	terminationRecordFunc     func(os.Signal) bool
)

// setTerminationRecord registers a mode's decision whether the first termination signal ends the process and so owns the exit.log line (D102). RPC mode decides that a signal during a shutdown that another trigger started does not: that shutdown ends the process, and its exit writes the line that says so. Passing nil clears it; with none registered, the first signal is recorded.
func setTerminationRecord(fn func(os.Signal) bool) {
	terminationShutdownMu.Lock()
	defer terminationShutdownMu.Unlock()
	terminationRecordFunc = fn
}

// setTerminationPrelude registers the work a mode needs done the moment a termination signal arrives, before either
// signal handler kills tracked children or disposes anything. Passing nil clears it.
func setTerminationPrelude(fn func()) {
	terminationShutdownMu.Lock()
	defer terminationShutdownMu.Unlock()
	terminationPreludeFunc = fn
}
