package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// runWriterStartJSON runs `pig --mode json -p <command>` with the writer-start fixture of sdk and returns the records of the stdout stream.
func runWriterStartJSON(t *testing.T, binary, root, sdk, command string) (records []rpcRecord, stdout string) {
	t.Helper()
	home := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), testbudget.Wait(t))
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "--mode", "json", "--model", "test-faux/faux-1", "--no-session", "-e", filepath.Join(root, "test", "parity", "testdata", "writer-start", sdk), "-p", command)
	cmd.Dir = t.TempDir()
	cmd.Env = append(cmd.Environ(), "PIG_HOME="+home, "PI_HOME="+home, "PIG_CODING_AGENT_DIR="+filepath.Join(home, "agent"), "PI_CODING_AGENT_DIR="+filepath.Join(home, "agent"), "PIG_TEST_FAUX=1", "PIG_SDK_GO_ROOT="+filepath.Join(root, "extensions", "sdk"))
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("pig: %v\nstderr: %s", err, stderr.String())
	}
	for line := range bytes.SplitSeq(out.Bytes(), []byte("\n")) {
		var record rpcRecord
		if json.Unmarshal(line, &record) == nil {
			records = append(records, record)
		}
	}
	return records, out.String()
}

// countCustomMessage counts the message_start or message_end records (phase) of a custom message with customType.
func countCustomMessage(log []rpcRecord, phase, customType string) int {
	found := 0
	for _, record := range log {
		if message, _ := record["message"].(map[string]any); record["type"] == phase && message["customType"] == customType {
			found++
		}
	}
	return found
}
