//go:build !pig_strip_mcp && !pig_strip_docs

package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runDocsPath runs `pig docs <sub>` with root as PIG_HOME and returns its stdout; it fails the test unless the command succeeds quietly.
func runDocsPath(t *testing.T, binary, root, sub string) string {
	t.Helper()
	home := t.TempDir()
	cmd := exec.CommandContext(t.Context(), binary, "docs", sub)
	cmd.Dir = home
	cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "PIG_HOME="+root,
		"PIG_CODING_AGENT_DIR="+filepath.Join(home, "agent"), "PI_CODING_AGENT_DIR=")
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil || errOut.Len() != 0 {
		t.Fatalf("pig docs %s: %v, stderr %q", sub, err, errOut.String())
	}
	return out.String()
}

// runReadOnlyRootPrompt runs `-p "What is 20+22?"` against a scripted OpenAI-compatible model with root as PIG_HOME and a separate writable agent dir. It fails unless the run answers 42, and returns the system prompt the model received and stderr.
func runReadOnlyRootPrompt(t *testing.T, binary, root string) (system, stderr string) {
	t.Helper()
	home := t.TempDir()
	agentDir := filepath.Join(home, "agent")
	if err := os.MkdirAll(agentDir, 0o700); err != nil {
		t.Fatal(err)
	}
	seedFirstRunDone(t, agentDir)
	chat := startScriptedChatServer(t, chatText("42"))
	models, _ := json.Marshal(map[string]any{"providers": map[string]any{"fixture": map[string]any{
		"api": "openai-completions", "baseUrl": chat.URL, "apiKey": "fixture",
		"models": []any{map[string]any{"id": "test", "name": "Test", "contextWindow": 100000, "maxTokens": 4096}},
	}}})
	if err := os.WriteFile(filepath.Join(agentDir, "models.json"), models, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), binary, "--model", "fixture/test", "--no-session", "-p", "What is 20+22?")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"PIG_HOME="+root, "PIG_CODING_AGENT_DIR="+agentDir, "PIG_OFFLINE=1", "PI_SKIP_VERSION_CHECK=1")
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil || strings.TrimSpace(out.String()) != "42" {
		t.Fatalf("pig -p: %v, stdout %q, want 42\nstderr:\n%s", err, out.String(), errOut.String())
	}
	requests := chat.recorded()
	if len(requests) != 1 {
		t.Fatalf("the model received %d requests, want 1", len(requests))
	}
	return requests[0].System, errOut.String()
}
