package rpcclient

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Ports of upstream test/rpc.test.ts against a real `pig --mode rpc`
// subprocess. Upstream drives anthropic/claude-sonnet-4-5 with an API key;
// these drive PiG's hermetic test-faux provider, whose "reply with exactly:"
// prompt returns the requested text. A tiny keepRecentTokens lets a single
// exchange compact, as upstream's live model output does.

type rpcModeFixture struct {
	client   *RpcClient
	agentDir string
	cwd      string
}

func (f rpcModeFixture) promptAndWait(t *testing.T, message string) []JsonAgentSessionEvent {
	t.Helper()
	events, err := f.client.PromptAndWait(message, nil, DefaultTimeout)
	if err != nil {
		t.Fatal(err)
	}
	return events
}

// sessionFileEntries reads the single session file under agentDir/sessions,
// as upstream reads sessionDir/sessions/<cwd dir>/*.jsonl.
func (f rpcModeFixture) sessionFileEntries(t *testing.T) []map[string]any {
	t.Helper()
	sessionDirs, err := os.ReadDir(filepath.Join(f.agentDir, "sessions"))
	if err != nil || len(sessionDirs) == 0 {
		t.Fatalf("no session directory: %v", err)
	}
	cwdDir := filepath.Join(f.agentDir, "sessions", sessionDirs[0].Name())
	files, err := filepath.Glob(filepath.Join(cwdDir, "*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("session files = %v, %v; want exactly one", files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var entries []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("session line %q: %v", line, err)
		}
		entries = append(entries, entry)
	}
	return entries
}

func entriesOfType(entries []map[string]any, typ string) []map[string]any {
	var out []map[string]any
	for _, entry := range entries {
		if entry["type"] == typ {
			out = append(out, entry)
		}
	}
	return out
}

func messageRole(entry map[string]any) string {
	message, _ := entry["message"].(map[string]any)
	role, _ := message["role"].(string)
	return role
}

func entryIDs(entries []SessionEntry) []string {
	ids := make([]string, len(entries))
	for i, entry := range entries {
		ids[i] = entry.ID
	}
	return ids
}
