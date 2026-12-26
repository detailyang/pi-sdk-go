package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// sessionEntrySurrogateFixture holds raw Pi session lines whose non-message fields carry lone UTF-16 units. Pi session-manager.ts parses each line with JSON.parse and writes entries with JSON.stringify, so every unit survives as the same \udXXX escape.
var sessionEntrySurrogateFixture = []string{
	`{"type":"message","id":"00000001","parentId":null,"timestamp":"2026-07-01T00:00:00.001Z","message":{"role":"user","content":"hi","timestamp":1}}`,
	`{"type":"session_info","id":"00000002","parentId":"00000001","timestamp":"2026-07-01T00:00:00.002Z","name":"a\ud800b"}`,
	`{"type":"label","id":"00000003","parentId":"00000002","timestamp":"2026-07-01T00:00:00.003Z","targetId":"00000001","label":"l\udfff"}`,
	`{"type":"custom","customType":"c\ud800","data":{"k\ud800":"v\udfff"},"id":"00000004","parentId":"00000003","timestamp":"2026-07-01T00:00:00.004Z"}`,
	`{"type":"custom_message","customType":"cm\ud800","content":"x\ud800","display":true,"details":{"d":"\udfff"},"id":"00000005","parentId":"00000004","timestamp":"2026-07-01T00:00:00.005Z"}`,
	`{"type":"compaction","id":"00000006","parentId":"00000005","timestamp":"2026-07-01T00:00:00.006Z","summary":"s\ud800","firstKeptEntryId":"00000001","tokensBefore":5,"details":{"d":"\ud800"},"fromHook":true}`,
	`{"type":"branch_summary","id":"00000007","parentId":"00000006","timestamp":"2026-07-01T00:00:00.007Z","fromId":"00000001","summary":"b\udfff","details":{"d":"\udfff"},"fromHook":true}`,
	`{"type":"model_change","id":"00000008","parentId":"00000007","timestamp":"2026-07-01T00:00:00.008Z","provider":"p\ud800","modelId":"m\udfff"}`,
}

func writeSessionEntrySurrogateFixture(t *testing.T, home string) string {
	t.Helper()
	path := filepath.Join(home, "entries.jsonl")
	header, err := json.Marshal(codingagent.SessionHeader{Type: "session", Version: codingagent.CurrentSessionVersion, ID: "01900000-0000-7000-8000-000000000002", Timestamp: "2026-07-01T00:00:00.000Z", CWD: home})
	if err != nil {
		t.Fatal(err)
	}
	content := string(header) + "\n" + strings.Join(sessionEntrySurrogateFixture, "\n") + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// runSessionEntryRPC runs one RPC process against the session file and returns each successful response line by request ID.
func runSessionEntryRPC(t *testing.T, binary, home, path string, commands ...string) map[string]string {
	t.Helper()
	responses := runSessionEntryRPCResponses(t, binary, home, path, commands...)
	for id, line := range responses {
		var envelope struct{ Success bool }
		if err := json.Unmarshal([]byte(line), &envelope); err != nil || !envelope.Success {
			t.Fatalf("request %s failed: %s", id, line)
		}
	}
	return responses
}

// runSessionEntryRPCResponses returns every response line, successful or not, by request ID.
func runSessionEntryRPCResponses(t *testing.T, binary, home, path string, commands ...string) map[string]string {
	t.Helper()
	cmd := exec.Command(binary, "--offline", "--mode", "rpc", "--model", "test-faux/faux-1", "--session", path, "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-themes", "--no-context-files")
	cmd.Dir = home
	cmd.Env = append(os.Environ(), "PIG_TEST_FAUX=1", "PIG_HOME="+home, "PIG_CODING_AGENT_DIR="+filepath.Join(home, "agent"), "PI_CODING_AGENT_DIR="+filepath.Join(home, "agent"))
	cmd.Stdin = strings.NewReader(strings.Join(commands, "\n") + "\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("RPC: %v\n%s", err, stderr.String())
	}
	responses := map[string]string{}
	for line := range strings.SplitSeq(stdout.String(), "\n") {
		var envelope struct {
			ID   string
			Type string
		}
		if line == "" || json.Unmarshal([]byte(line), &envelope) != nil || envelope.Type != "response" {
			continue
		}
		responses[envelope.ID] = line
	}
	for _, command := range commands {
		var request struct{ ID string }
		if err := json.Unmarshal([]byte(command), &request); err != nil {
			t.Fatal(err)
		}
		if _, ok := responses[request.ID]; !ok {
			t.Fatalf("no %s response: %s\n%s", request.ID, stdout.String(), stderr.String())
		}
	}
	return responses
}

type rawRPCTreeNode struct {
	Entry struct {
		ID string `json:"id"`
	} `json:"entry"`
	Children []rawRPCTreeNode `json:"children"`
	Label    json.RawMessage  `json:"label"`
}

func rawRPCTreeLabel(nodes []rawRPCTreeNode, id string) json.RawMessage {
	for _, node := range nodes {
		if node.Entry.ID == id {
			return node.Label
		}
		if label := rawRPCTreeLabel(node.Children, id); label != nil {
			return label
		}
	}
	return nil
}
