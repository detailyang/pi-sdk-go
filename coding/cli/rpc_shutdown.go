package cli

import (
	"sync"
	"sync/atomic"
)

// rpcShutdown serializes input EOF, extension shutdown requests and disposal.
type rpcShutdown struct {
	// detach writes the Session events already published to stdout and
	// stops writing later ones.
	detach func()
	// dispose emits session_shutdown and disposes the Session.
	dispose func()
	// flush is flushRawStdout: the aborted run's in-process work finishes
	// before the process exits.
	flush func()
	exit  func(code int)
	// settle runs before stdin end starts shutdown: Pi reads stdin's end in an event-loop iteration of its own, after the microtasks of every earlier line and of a published agent_end (rpc-mode.ts:355-360,802-805). It returns false when the mode ended meanwhile, which abandons the shutdown. It may be nil.
	settle func() bool

	// disposing is set by the caller that runs the dispose; disposed closes when that dispose has ended.
	disposing atomic.Bool
	disposed  chan struct{}

	// Wait for the first bind before dispatching session_shutdown.
	bound <-chan struct{}

	// Only one caller may close the session.
	exiting atomic.Bool

	mu        sync.Mutex
	started   bool
	startedCh chan struct{}
}

func newRPCShutdown(detach, dispose, flush func(), exit func(code int)) *rpcShutdown {
	return &rpcShutdown{
		detach: detach, dispose: dispose, flush: flush, exit: exit,
		startedCh: make(chan struct{}), disposed: make(chan struct{}),
	}
}

// flushAndExit ends the process with code after an optional stdout flush. The first exit that starts decides the status, as the first process.exit does (rpc-mode.ts:728-744): stopping the extension processes inside an exit completes a pending dispose, whose own exit would otherwise race the first one's os.Exit.
func (s *rpcShutdown) flushAndExit(flush bool, code int) {
	if s.exiting.Load() {
		return
	}
	if flush {
		s.flush()
		if s.exiting.Load() {
			return
		}
	}
	if !s.exiting.CompareAndSwap(false, true) {
		return
	}
	s.exit(code)
}

// drained handles a Node event-loop drain after stdin ended: Pi's process exits 0 when its loop empties.
func (s *rpcShutdown) drained() { s.flushAndExit(false, 0) }

// Started returns a channel closed when a trigger has started shutdown.
func (s *rpcShutdown) Started() <-chan struct{} { return s.startedCh }

// inputEnd handles stdin end. After shutdown started it does nothing: the started dispose finishes and exits. It reports false in that case, so the caller leaves the process to that shutdown's exit.
func (s *rpcShutdown) inputEnd() bool {
	if s.settle != nil && !s.settle() {
		return true
	}
	if s.begin() {
		s.flushAndExit(true, 0)
		return true
	}
	return false
}

// requested handles an extension's ctx.shutdown() once the gate's check passes. After shutdown started it does nothing.
func (s *rpcShutdown) requested() {
	if s.begin() {
		s.flushAndExit(true, 0)
	}
}

// finish also disposes sessions that return before processing input.
func (s *rpcShutdown) finish() {
	s.claim()
	s.startDispose()
}

// begin starts shutdown and disposes the runtime when no trigger has started
// it, and reports whether it did.
func (s *rpcShutdown) begin() bool {
	if !s.claim() {
		return false
	}
	s.runDispose()
	return true
}

// claim marks the shutdown as started by the caller, which must then run it (runDispose). It reports false when another trigger started it.
func (s *rpcShutdown) claim() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return false
	}
	s.started = true
	close(s.startedCh)
	return true
}

// runDispose is the shutdown a trigger that claimed it runs: the events already published reach stdout, then the runtime is disposed. It runs once. A trigger that loses the race to another caller, the mode's finish, waits for that dispose to end before it returns, because its exit would otherwise end the process under the running session_shutdown handlers.
func (s *rpcShutdown) runDispose() {
	if !s.startDispose() {
		<-s.disposed
	}
}

// startDispose runs the dispose unless another caller has, and reports whether it ran it. It does not wait for a dispose that is running.
func (s *rpcShutdown) startDispose() bool {
	if !s.disposing.CompareAndSwap(false, true) {
		return false
	}
	defer close(s.disposed)
	if s.bound != nil {
		<-s.bound
	}
	s.detach()
	s.dispose()
	return true
}
