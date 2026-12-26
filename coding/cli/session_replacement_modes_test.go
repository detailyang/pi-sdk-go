package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// replaceLogLines returns the fixture's log with the per-process random instance
// identities replaced by first-seen ordinals (A, B, ...), so a test asserts which
// events shared an extension instance without depending on the random values.
func replaceLogLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read replace log: %v", err)
	}
	ordinals := map[string]string{}
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		fields := strings.Fields(line)
		for i, field := range fields {
			if id, ok := strings.CutPrefix(field, "instance="); ok {
				if _, seen := ordinals[id]; !seen {
					ordinals[id] = string(rune('A' + len(ordinals)))
				}
				fields[i] = "instance=" + ordinals[id]
			}
		}
		lines = append(lines, strings.Join(fields, " "))
	}
	return lines
}

func sessionReplaceFixture(t *testing.T) string {
	t.Helper()
	fixture, err := filepath.Abs(filepath.Join("testdata", "session-replace.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	return fixture
}

// rpcResponseData returns the data object of the successful response to id.
func rpcResponseData(t *testing.T, p *rpcProcess, id string) map[string]any {
	t.Helper()
	var data map[string]any
	p.await("response "+id, func(record rpcRecord) bool {
		if record["type"] != "response" || record["id"] != id {
			return false
		}
		if record["success"] != true {
			t.Fatalf("response %s = %v\n%s", id, record, p.stderr.String())
		}
		data, _ = record["data"].(map[string]any)
		return true
	})
	return data
}

const piStaleMessage = "This extension ctx is stale after session replacement or reload. Do not use a captured pi or command ctx after ctx.newSession(), ctx.fork(), ctx.switchSession(), or ctx.reload(). For newSession, fork, and switchSession, move post-replacement work into withSession and use the ctx passed to withSession. For reload, do not use the old ctx after await ctx.reload()."
