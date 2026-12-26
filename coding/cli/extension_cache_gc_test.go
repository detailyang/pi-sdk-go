package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding/extension/host/runtimecell"
)

// beyondCacheRetention moves a fake clock past the 30-day retention of an unused entry.
const beyondCacheRetention = 90 * 24 * time.Hour

// isolateAutomaticCacheGC gives a test its own agent directory, an empty schedule, and the production
// collector and hooks, which the cleanup restores.
func isolateAutomaticCacheGC(t *testing.T) (cacheRoot string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("PIG_HOME", home)
	t.Setenv("PI_HOME", home)
	t.Setenv("PIG_CODING_AGENT_DIR", filepath.Join(home, "agent"))
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(home, "agent"))
	run, prune, now, rename, removeAll := automaticCacheGCRun, automaticCacheGCPrune, automaticCacheGCNow, automaticCacheGCRename, automaticCacheGCRemoveAll
	t.Cleanup(func() {
		stopAutomaticExtensionCacheGC()
		resetAutomaticExtensionCacheGC()
		automaticCacheGCRun, automaticCacheGCPrune, automaticCacheGCNow, automaticCacheGCRename, automaticCacheGCRemoveAll = run, prune, now, rename, removeAll
	})
	resetAutomaticExtensionCacheGC()
	return filepath.Join(home, "cache")
}

// publishExpiredCacheEntry publishes a cache entry and returns a clock far enough ahead that retention has
// expired it.
func publishExpiredCacheEntry(t *testing.T, cacheRoot string) (entry string, later func() time.Time) {
	t.Helper()
	dir := filepath.Join(cacheRoot, "cells", "go", "deadbeef")
	published, err := runtimecell.PublishArtifact(context.Background(), dir, "runner", "deadbeef", "go", func(scratch string) (string, error) {
		artifact := filepath.Join(scratch, "runner")
		return artifact, os.WriteFile(artifact, make([]byte, 1024), 0o755)
	})
	if err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(beyondCacheRetention)
	return published.Dir, func() time.Time { return future }
}

// The collection that found an entry busy still finishes: it records its marker, so the next start does not
// repeat it. NFS renames a file open elsewhere to `.nfs*` and answers EBUSY when the collection removes it;
// the old code returned that as an error, never wrote the marker, and collected again on every start.
func TestAutomaticExtensionCacheGCWritesMarkerWhenAnEntryIsBusy(t *testing.T) {
	cacheRoot := isolateAutomaticCacheGC(t)
	_, later := publishExpiredCacheEntry(t, cacheRoot)
	automaticCacheGCNow = later
	automaticCacheGCRemoveAll = func(path string) error {
		return &os.PathError{Op: "unlink", Path: filepath.Join(path, ".nfs0000000000000042"), Err: syscall.EBUSY}
	}
	if err := runAutomaticExtensionCacheGC(t.Context(), nil); err != nil {
		t.Fatalf("collection with a busy entry failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cacheRoot, ".last-auto-gc")); err != nil {
		t.Fatalf("no marker after a collection that skipped a busy entry: %v", err)
	}
}

// A real failure still leaves the marker unwritten, so the next start collects again.
func TestAutomaticExtensionCacheGCWritesNoMarkerOnRealFailure(t *testing.T) {
	cacheRoot := isolateAutomaticCacheGC(t)
	_, later := publishExpiredCacheEntry(t, cacheRoot)
	automaticCacheGCNow = later
	automaticCacheGCRemoveAll = func(string) error { return syscall.EACCES }
	if err := runAutomaticExtensionCacheGC(t.Context(), nil); err == nil {
		t.Fatal("collection with a permission failure succeeded")
	}
	if _, err := os.Stat(filepath.Join(cacheRoot, ".last-auto-gc")); !os.IsNotExist(err) {
		t.Fatalf("marker written after a failed collection: %v", err)
	}
}

// The marker suppresses the next collection for a day, measured by the collector's clock.
func TestAutomaticExtensionCacheGCMarkerSuppressesTheNextRunWithinTheInterval(t *testing.T) {
	cacheRoot := isolateAutomaticCacheGC(t)
	var prunes atomic.Int32
	automaticCacheGCPrune = func(options runtimecell.CacheLifecycleOptions) (runtimecell.CacheReport, error) {
		prunes.Add(1)
		return runtimecell.PruneCaches(options)
	}
	written := time.Now()
	automaticCacheGCNow = func() time.Time { return written }
	if err := runAutomaticExtensionCacheGC(t.Context(), nil); err != nil || prunes.Load() != 1 {
		t.Fatalf("first run: prunes=%d err=%v", prunes.Load(), err)
	}
	info, err := os.Stat(filepath.Join(cacheRoot, ".last-auto-gc"))
	if err != nil {
		t.Fatal(err)
	}
	markerTime := info.ModTime()

	automaticCacheGCNow = func() time.Time { return markerTime.Add(23 * time.Hour) }
	if err := runAutomaticExtensionCacheGC(t.Context(), nil); err != nil || prunes.Load() != 1 {
		t.Fatalf("run inside the interval: prunes=%d err=%v", prunes.Load(), err)
	}
	automaticCacheGCNow = func() time.Time { return markerTime.Add(25 * time.Hour) }
	if err := runAutomaticExtensionCacheGC(t.Context(), nil); err != nil || prunes.Load() != 2 {
		t.Fatalf("run after the interval: prunes=%d err=%v", prunes.Load(), err)
	}
}

// A cancelled collection records no marker, so it is not mistaken for a finished one.
func TestAutomaticExtensionCacheGCCancelledWritesNoMarker(t *testing.T) {
	cacheRoot := isolateAutomaticCacheGC(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := runAutomaticExtensionCacheGC(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(filepath.Join(cacheRoot, ".last-auto-gc")); !os.IsNotExist(err) {
		t.Fatalf("marker written by a cancelled collection: %v", err)
	}
}

// A collection cancelled while it removes its last entry writes no marker, even when the file system then reports
// that entry busy: a busy entry is skipped, but the run did not finish.
func TestAutomaticExtensionCacheGCCancelledAtTheLastEntryWritesNoMarker(t *testing.T) {
	cacheRoot := isolateAutomaticCacheGC(t)
	_, later := publishExpiredCacheEntry(t, cacheRoot)
	automaticCacheGCNow = later
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	automaticCacheGCRename = func(source, _ string) error {
		cancel()
		return &os.LinkError{Op: "rename", Old: source, New: source + ".tombstone", Err: syscall.EBUSY}
	}
	if err := runAutomaticExtensionCacheGC(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(filepath.Join(cacheRoot, ".last-auto-gc")); !os.IsNotExist(err) {
		t.Fatalf("marker written by a cancelled collection: %v", err)
	}
}
