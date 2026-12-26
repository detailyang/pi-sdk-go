package cli

import (
	"fmt"
	"strings"
	"testing"
)

// largeRPCSession is a 4000-entry Session whose compaction is not trivial.
func largeRPCSession() string {
	var session strings.Builder
	session.WriteString(`{"type":"session","version":3,"id":"rpc-large","timestamp":"2026-01-01T00:00:00Z","cwd":"."}` + "\n")
	parent := "null"
	for i := range 4000 {
		id := fmt.Sprintf("m%d", i)
		role, content := "user", fmt.Sprintf(`[{"type":"text","text":"question %d %s"}]`, i, strings.Repeat("x", 200))
		if i%2 == 1 {
			role, content = "assistant", fmt.Sprintf(`[{"type":"text","text":"answer %d %s"}],"api":"test-faux","provider":"test-faux","model":"faux-1","usage":{"input":1,"output":1,"cacheRead":0,"cacheWrite":0,"totalTokens":2,"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0,"total":0}},"stopReason":"stop"`, i, strings.Repeat("y", 200))
		}
		fmt.Fprintf(&session, `{"type":"message","id":%q,"parentId":%s,"timestamp":"2026-01-01T00:00:01Z","message":{"role":%q,"content":%s,"timestamp":1767225603000}}`+"\n", id, parent, role, content)
		parent = `"` + id + `"`
	}
	return session.String()
}

// responseID is a response's id. A response to a line PiG could not parse has none; the test fails with the record instead of
// panicking, which would stop every later test of the package.
func responseID(t *testing.T, record rpcRecord) string {
	t.Helper()
	id, ok := record["id"].(string)
	if !ok {
		t.Fatalf("response without an id: %v", record)
	}
	return id
}
