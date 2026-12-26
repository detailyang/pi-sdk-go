package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofrs/flock"

	"github.com/Pi-in-Go/PiG/coding/extension/host/runtimecell"
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	"github.com/Pi-in-Go/PiG/coding/extension/pigsdk"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/configroot"
)

// currentSDKFingerprints returns the fingerprints of every SDK staged under the config root, by this build or another one sharing it, so a collection keeps every build some PiG can still select. It is nil when the staged SDKs cannot be listed, which classifies no build by its SDK.
func currentSDKFingerprints() map[string]struct{} {
	fingerprints, err := pigsdk.LiveFingerprints(codingagent.ConfigRoot())
	if err != nil {
		return nil
	}
	return fingerprints
}

// automaticCacheLimit bounds the extension cache the daily automatic prune leaves behind. Entries the current
// extensions use, and entries in use, are never removed to meet it, so the cache can exceed it.
// pig additive (D20): the packed-runtime cache has no upstream equivalent.
var automaticCacheLimit int64 = 5 << 30

// runAutomaticExtensionCacheGC collects the shared extension cache once a day. A collection that skipped
// entries that were in use still records its marker; a failed or cancelled one does not, and runs again at
// the next start. It runs in the background (startAutomaticExtensionCacheGC), never before pig accepts input.
func runAutomaticExtensionCacheGC(ctx context.Context, configs []subprocess.ExtConfig) error {
	cacheRoot := configroot.CacheRoot(codingagent.ConfigRoot())
	if err := os.MkdirAll(cacheRoot, 0o755); err != nil {
		return err
	}
	marker := filepath.Join(cacheRoot, ".last-auto-gc")
	autoGCDue := func() bool {
		info, err := os.Stat(marker)
		// pig additive (D20): bound automatic cleanup of packed-runtime caches to once daily.
		return err != nil || automaticCacheGCNow().Sub(info.ModTime()) >= 24*time.Hour
	}
	if !autoGCDue() {
		return nil
	}
	// The collection never waits for the lock: a holder is already collecting.
	lock := flock.New(filepath.Join(cacheRoot, ".auto-gc.lock"))
	locked, err := lock.TryLock()
	if err != nil || !locked {
		return err
	}
	defer func() { _ = lock.Unlock() }()
	if !autoGCDue() {
		return nil
	}
	current, resolutionErrors := subprocess.CurrentCacheEntries(configs, cacheRoot)
	if len(resolutionErrors) > 0 {
		return fmt.Errorf("resolve current extension cache roots: %v", resolutionErrors)
	}
	limit := automaticCacheLimit
	report, err := automaticCacheGCPrune(runtimecell.CacheLifecycleOptions{
		Context: ctx, CacheRoot: cacheRoot, Current: current, LiveFingerprints: currentSDKFingerprints(), MaxSize: &limit,
		Now: automaticCacheGCNow, Rename: automaticCacheGCRename, RemoveAll: automaticCacheGCRemoveAll,
	})
	if err != nil {
		return err
	}
	if len(report.Errors) > 0 {
		return fmt.Errorf("prune extension cache: %s", strings.Join(report.Errors, "; "))
	}
	temporary, err := os.CreateTemp(cacheRoot, ".last-auto-gc-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	if err := temporary.Close(); err != nil {
		_ = os.Remove(temporaryPath)
		return err
	}
	if err := os.Rename(temporaryPath, marker); err != nil {
		_ = os.Remove(temporaryPath)
		return err
	}
	return nil
}
