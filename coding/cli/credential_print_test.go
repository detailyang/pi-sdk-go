package cli

// pi: packages/coding-agent/src/cli/credential-print.ts
// pi: packages/coding-agent/src/main.ts

// Ports upstream packages/coding-agent/test/credential-print.test.ts and adds
// command-level coverage for output form, exit codes, and secret exposure.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

// misspelledCredentialsFlag is the upstream test's deliberately misspelled option.
const misspelledCredentialsFlag = "credentails" //nolint:misspell // the typo is the input under test

func writeAuthJSON(t *testing.T, agentDir string, content map[string]ai.Credential) {
	t.Helper()
	data, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "auth.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}
