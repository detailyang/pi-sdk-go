package cli

import (
	"context"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/coding/extension/host/runtimecell"
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
)

// The daily collection of the shared extension cache runs in the background, after a mode has taken over the
// terminal or the protocol streams and while it accepts input. Loading extensions only schedules it. A
// collection of a large cache on a network file system takes minutes, and the first version ran before pig
// accepted input.
//
// pig additive (D20): the packed-runtime cache has no upstream equivalent; Pi has no cache collection at startup.

// automaticCacheGCStopWait bounds how long process exit waits for a cancelled collection to unwind.
// pig additive (D20): the packed-runtime cache has no upstream equivalent.
const automaticCacheGCStopWait = 2 * time.Second

// Test seams: the collector, its clock, and the file system operations it removes entries with.
var (
	automaticCacheGCRun       = runAutomaticExtensionCacheGC
	automaticCacheGCPrune     = runtimecell.PruneCaches
	automaticCacheGCNow       = time.Now
	automaticCacheGCRename    func(string, string) error
	automaticCacheGCRemoveAll func(string) error
)

// extensionCacheGCTask owns the background collection: scheduled by extension loads, started once by a mode,
// cancelled and drained at exit.
type extensionCacheGCTask struct {
	mu        sync.Mutex
	scheduled bool
	configs   []subprocess.ExtConfig
	started   bool
	cancel    context.CancelFunc
	done      chan struct{}
}

var extensionCacheGC extensionCacheGCTask

// scheduleAutomaticExtensionCacheGC records the extension set the collection protects. The latest load wins,
// including a /reload before the collection starts. It never touches the cache.
func scheduleAutomaticExtensionCacheGC(configs []subprocess.ExtConfig) {
	extensionCacheGC.mu.Lock()
	defer extensionCacheGC.mu.Unlock()
	extensionCacheGC.scheduled = true
	extensionCacheGC.configs = append([]subprocess.ExtConfig(nil), configs...)
}

// stopAutomaticExtensionCacheGC cancels the collection and waits for it to unwind, for a bounded time, so a
// file system call that does not return cannot hold the process open. An unfinished collection leaves
// tombstones the next collection removes.
func stopAutomaticExtensionCacheGC() {
	extensionCacheGC.mu.Lock()
	cancel, done := extensionCacheGC.cancel, extensionCacheGC.done
	extensionCacheGC.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-time.After(automaticCacheGCStopWait):
	}
}
