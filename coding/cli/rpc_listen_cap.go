package cli

import (
	"sync"
	"time"
)

// pig additive (D232): listenMaxConnections bounds the connections a --listen server holds at once: each one builds a full session, and with the isolated default its own extension processes, so an unbounded count is bounded only by memory and descriptors. A connection still waiting for the build lock counts.
const listenMaxConnections = 64

// pig additive (D232): listenRefusalWriteTimeout bounds the one line a refused connection is sent, written inline in the accept loop, so a peer that never reads cannot hold the loop. It counts from the Write: nothing is computed between arming it and the Write call.
var listenRefusalWriteTimeout = time.Second

// listenAdmission counts the live connections of a --listen server and refuses the one past max. pig additive (D232).
type listenAdmission struct {
	mu     sync.Mutex
	max    int
	live   int
	atCap  bool
	notify func(max int) // called once on entering the at-cap state
}
