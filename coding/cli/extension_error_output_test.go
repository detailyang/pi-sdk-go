//go:build unix

package cli

import (
	"path/filepath"
	"testing"
)

func failingHandlerFixture(t *testing.T) string {
	t.Helper()
	fixture, err := filepath.Abs(filepath.Join("testdata", "failing-handler.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	return fixture
}
