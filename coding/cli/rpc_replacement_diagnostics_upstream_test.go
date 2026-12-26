package cli

// Ports packages/coding-agent/test/rpc-replacement-diagnostics.test.ts (Pi c47ad0432bb8, #12115, related to #11264).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeReplacementSettings(t *testing.T, agentDir string, enabledModels []string) {
	t.Helper()
	settings, err := json.Marshal(map[string]any{"defaultProvider": "fake", "defaultModel": "fake-model", "enabledModels": enabledModels})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "settings.json"), settings, 0o600); err != nil {
		t.Fatal(err)
	}
}
