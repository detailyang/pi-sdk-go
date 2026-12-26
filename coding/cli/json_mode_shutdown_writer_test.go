package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func shutdownWriterCommand(ctx context.Context, t *testing.T, binary, root string, args ...string) *exec.Cmd {
	t.Helper()
	home := t.TempDir()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = t.TempDir()
	cmd.Env = append(cmd.Environ(), "PIG_HOME="+home, "PI_HOME="+home, "PIG_CODING_AGENT_DIR="+filepath.Join(home, "agent"), "PI_CODING_AGENT_DIR="+filepath.Join(home, "agent"), "PIG_TEST_FAUX=1", "PIG_SDK_GO_ROOT="+filepath.Join(root, "extensions", "sdk"))
	return cmd
}

// assertJSONStreamEndsAtAgentSettled fails unless stdout's last line is a complete agent_settled record ended by a newline, and no line carries what a
// session_shutdown handler emits.
func assertJSONStreamEndsAtAgentSettled(t *testing.T, stdout []byte) {
	t.Helper()
	if !bytes.HasSuffix(stdout, []byte("}\n")) {
		t.Fatalf("stdout does not end with a newline-terminated record; tail: %q", lastBytes(stdout, 200))
	}
	lines := bytes.Split(bytes.TrimSuffix(stdout, []byte("\n")), []byte("\n"))
	var last struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(lines[len(lines)-1], &last); err != nil || last.Type != "agent_settled" {
		t.Errorf("last stdout line = %q, want agent_settled (Pi writes nothing after it)", lastBytes(lines[len(lines)-1], 300))
	}
	for _, line := range lines {
		if bytes.Contains(line, []byte("shutdown-entry")) || bytes.Contains(line, []byte("shutdown-name")) || bytes.Contains(line, []byte("shutdown-text")) || bytes.Contains(line, []byte("shutdown-label")) {
			t.Errorf("stdout carries what session_shutdown emitted: %q", lastBytes(line, 300))
		}
	}
}

func lastBytes(b []byte, n int) []byte {
	if len(b) > n {
		return b[len(b)-n:]
	}
	return b
}

// readShutdownSessionEntries returns "type[:customType|name|label]" for every record of the one session file under dir.
func readShutdownSessionEntries(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("session files under %s = %v (%v), want one", dir, files, err)
	}
	file, err := os.Open(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	var entries []string
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 4<<20)
	for scanner.Scan() {
		var record struct {
			Type       string  `json:"type"`
			CustomType string  `json:"customType"`
			Name       string  `json:"name"`
			Label      *string `json:"label"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatalf("session record %q: %v", scanner.Text(), err)
		}
		entry := record.Type
		switch {
		case record.CustomType != "":
			entry += ":" + record.CustomType
		case record.Name != "":
			entry += ":" + record.Name
		case record.Label != nil:
			entry += ":" + *record.Label
		}
		entries = append(entries, entry)
	}
	return entries
}
