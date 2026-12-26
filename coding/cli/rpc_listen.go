package cli

import (
	"context"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
)

// pig additive (D232): connectionFlushTimeout bounds how long a connection's exit waits for its pending records to reach a peer that may have stopped reading.
const connectionFlushTimeout = 5 * time.Second

// flushConnectionTail waits for a connection's pending records, then gives up: the exit that follows closes the connection, which unblocks a writer stuck on a peer that stopped reading. pig additive (D232).
func flushConnectionTail(tail *stdoutQueue) {
	//portlint:allow ctxbackground the exit path of a connection has no caller context; connectionFlushTimeout bounds the wait
	ctx, cancel := context.WithTimeout(context.Background(), connectionFlushTimeout)
	defer cancel()
	tail.Wait(ctx)
}

// listenHeapSettleDelay is how long the server must go without finishing a session build before it returns the heap of the burst to the operating system. pig additive (D232): no upstream counterpart; it is longer than one build (about 0.2 s with two extensions) and short against the two minutes Go's forced collection would wait.
const listenHeapSettleDelay = 3 * time.Second

// heapSettler returns memory to the operating system once a burst of session builds is over: sessions that start together allocate their builds' garbage side by side, so the heap goal of that moment is several times the live heap (1.8 GB for 421 MB live at 100 sessions with two extensions), and Go's scavenger keeps the pages until a collection runs, which an idle server does only after two minutes. Every finished build touches the settler; free runs once, delay after the last touch. pig additive (D232).
type heapSettler struct {
	delay time.Duration
	free  func()

	mu      sync.Mutex
	timer   *time.Timer
	stopped bool
}

// listenControls is the set of live connection sessions' signal controls; the server's termination hooks fan out to it. pig additive (D232).
type listenControls struct {
	mu       sync.Mutex
	next     int
	live     map[int]rpcSessionControls
	stopping bool
	// late joins the shutdowns of sessions that registered after the fan-out began.
	late sync.WaitGroup
}

// listenHosts is the set of extension Hosts of live connections. pig additive (D232).
type listenHosts struct {
	mu sync.Mutex
	m  map[*subprocess.Host]struct{}
}
