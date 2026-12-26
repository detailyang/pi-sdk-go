package cli

import (
	"bytes"
	"os"
	"testing"
)

// `pig --diagnose` produces a human-readable
// introspection dump. Tests pin section headers + the helper
// shapes (mask, credential label) so that:
//   - bug-report consumers can rely on stable section boundaries
//   - secret-shaped env vars never leak verbatim

// The warning must name a command that exists. pig has diagnose, not doctor.
func TestStaleSDKWarningNamesARealCommand(t *testing.T) {
	source, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(source, []byte("pig doctor")) {
		t.Error("main.go tells the user to run 'pig doctor', which is not a pig command")
	}
	if !bytes.Contains(source, []byte("pig diagnose")) {
		t.Error("the stale-SDK warning should point at 'pig diagnose'")
	}
}
