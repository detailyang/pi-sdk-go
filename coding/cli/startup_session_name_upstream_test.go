package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func startupNameSessionFixture(t *testing.T, projectDir, sessionFile string) {
	t.Helper()
	timestamp := time.Now().UTC()
	entries := []any{
		map[string]any{"type": "session", "version": 3, "id": "existing-session", "timestamp": timestamp.Format(time.RFC3339Nano), "cwd": projectDir},
		map[string]any{"type": "message", "id": "assistant-1", "parentId": nil, "timestamp": timestamp.Format(time.RFC3339Nano), "message": map[string]any{
			"role": "assistant", "content": []any{map[string]any{"type": "text", "text": "hello"}}, "provider": "anthropic", "model": "claude-sonnet-4-5", "timestamp": timestamp.UnixMilli(),
		}},
	}
	var data bytes.Buffer
	for _, entry := range entries {
		if err := json.NewEncoder(&data).Encode(entry); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(sessionFile, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func startupSessionInfoNames(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for line := range bytes.SplitSeq(bytes.TrimSpace(data), []byte{'\n'}) {
		var entry struct {
			Type string `json:"type"`
			Name string `json:"name"`
		}
		if err := json.Unmarshal(line, &entry); err != nil {
			t.Fatal(err)
		}
		if entry.Type == "session_info" {
			names = append(names, entry.Name)
		}
	}
	return names
}

func TestStartupNameSelection(t *testing.T) {
	for _, kind := range []string{"resume", "fork", "new", "unnamed"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "session.jsonl")
			startupNameSessionFixture(t, root, path)
			selection := startupSessionSelection{runtimeCWD: root, sessionDir: root}
			name := "CLI Named Session" // main normalizes the CLI argument before selection naming.
			switch kind {
			case "resume", "unnamed":
				selection.resumePath = path
			case "fork":
				selection.forkPath = path

			}
			if kind == "unnamed" {
				name = ""
			}
			applied, err := selection.applyName(name)

			if err != nil {
				t.Fatal(err)
			}
			wantApplied := kind == "resume" || kind == "fork"
			if applied != wantApplied {
				t.Fatalf("applied=%v want=%v", applied, wantApplied)
			}
			want := []string{}
			if wantApplied {
				want = append(want, "CLI Named Session")
			}
			if got := startupSessionInfoNames(t, path); !slices.Equal(got, want) {
				t.Fatalf("names=%q want=%q", got, want)
			}
		})
	}
}
