package subprocess

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// stripGoList runs `go list [-tags tags] args...` from this package's module.
func stripGoList(t *testing.T, tags string, args ...string) []string {
	t.Helper()
	if testing.Short() {
		t.Skip("go list of cmd/pig in -short mode")
	}
	cmd := []string{"list"}
	if tags != "" {
		cmd = append(cmd, "-tags", tags)
	}
	out, err := exec.Command("go", append(cmd, args...)...).Output()
	if err != nil {
		t.Fatalf("go %s: %v", strings.Join(append(cmd, args...), " "), err)
	}
	return strings.Fields(string(out))
}

// skipWithoutNodeExtensions skips a test that runs a Node extension in a
// build or process without the node-extensions feature (D92).
func skipWithoutNodeExtensions(t testing.TB) {
	t.Helper()
	testenv.RequireSubprocess(t, "node-extension")
	if err := nodeRuntimeUnavailable(); err != nil {
		t.Skip(err)
	}
}
