//go:build !pig_strip_self_update

package cli

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/packagemanager"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// This file is the boundary a Piglet Binary compiles out with the
// pig_strip_self_update tag: self_update_stripped.go replaces it.

// selfUpdateTimeout bounds the whole self-update (manifest fetch + binary
// download). Generous because a release binary can be tens of megabytes.
const selfUpdateTimeout = 5 * time.Minute

// errUpdateNotNeeded signals that the standalone tier found no newer release.
// It is not a failure: runSelfUpdate treats it as success.
var errUpdateNotNeeded = errors.New("up to date")

// binaryUpdateChecker is the interactive startup check for a newer standalone
// release, or nil when a Piglet strips self-update (no new-version notice).
// pig divergence (D39): standalone-binary self-update notice at startup.
func binaryUpdateChecker() func() *codingagent.BinaryUpdate {
	// pig additive (D92): a Piglet that strips self-update shows no notice, as its Binary does.
	if pigstrip.Has(pigstrip.ListFeatures, pigstrip.SelfUpdate) {
		return nil
	}
	return func() *codingagent.BinaryUpdate {
		if packagemanager.IsOfflineModeEnabled() {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		return codingagent.CheckForBinaryUpdate(ctx, &http.Client{Timeout: 6 * time.Second}, selfUpdateVersion())
	}
}
