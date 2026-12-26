package cli

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// jsonModeLines decodes pig --mode json output, one object per line.
func jsonModeLines(t *testing.T, stdout string) []map[string]any {
	t.Helper()
	var lines []map[string]any
	scanner := bufio.NewScanner(strings.NewReader(stdout))
	scanner.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for scanner.Scan() {
		var line map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			t.Fatalf("stdout line is not JSON: %q: %v", scanner.Text(), err)
		}
		lines = append(lines, line)
	}
	return lines
}

// toolExecutionEnd returns the tool_execution_end record for toolName.
func toolExecutionEnd(t *testing.T, lines []map[string]any, toolName string) map[string]any {
	t.Helper()
	for _, line := range lines {
		if line["type"] == "tool_execution_end" && line["toolName"] == toolName {
			return line
		}
	}
	t.Fatalf("no tool_execution_end for %s in %v", toolName, lines)
	return nil
}

// finalAssistantText returns the text of the last assistant message_end.
func finalAssistantText(lines []map[string]any) string {
	text := ""
	for _, line := range lines {
		if line["type"] != "message_end" {
			continue
		}
		message, _ := line["message"].(map[string]any)
		if message["role"] != "assistant" {
			continue
		}
		text = ""
		content, _ := message["content"].([]any)
		for _, block := range content {
			if block, ok := block.(map[string]any); ok && block["type"] == "text" {
				text += block["text"].(string)
			}
		}
	}
	return text
}

// sessionInfoName returns the latest session_info name recorded in the session
// file for sessionID under agentDir.
func sessionInfoName(t *testing.T, agentDir, sessionID string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(agentDir, "sessions", "*", "*"+sessionID+".jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("session file for %s: %v %v", sessionID, files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	name := ""
	for line := range strings.Lines(string(data)) {
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) == nil && entry["type"] == "session_info" {
			name, _ = entry["name"].(string)
		}
	}
	return name
}
