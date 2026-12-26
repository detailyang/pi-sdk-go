//go:build !pig_strip_self_update

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeSelfUpdateCommandSetting(t *testing.T, dir string, argv []string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"selfUpdateCommand": argv})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}
