package cli

import (
	"os"
	"testing"
)

// Pi's reload() discovers the extensions again (resource-loader.ts DefaultResourceLoader.reload) in JSON mode as in the others: a command that changes the extensions folder and awaits ctx.reload() leaves the extensions that are on disk loaded.

func requireMarker(t *testing.T, path, why string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("%s: %v", why, err)
	}
}
