package cli

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// Pi's 10470-rpc-session-replacement-start-once.test.ts (beffcde92dea, #12230): RPC mode runs the extensions' session_start once for a replacement
// Session, whatever command replaced it, and a client receives the events the session_start handlers emit, at startup and on every replacement.
// Pi runs the test on a real AgentSessionRuntime with an in-process extension; here pig runs as a process and the extension of
// testdata/session-start-once.mjs appends the same "start-marker" entry from session_start. The tests below are Pi's five cases with its inputs and its
// expectations: the markers `${reason}:${calls so far}` in the order of the calls, and the client's entry_appended events for them.

type startOnceRPC struct {
	t    *testing.T
	p    *rpcProcess
	log  string
	seen []rpcRecord
}

// send is Pi's send: it sends the command with an id, waits for its response and expects success. Every record read on the way is kept.
func (c *startOnceRPC) send(command map[string]any) rpcRecord {
	c.t.Helper()
	id := fmt.Sprintf("req-%d", len(c.seen))
	command["id"] = id
	c.p.sendJSON(command)
	var response rpcRecord
	c.p.await("the response to "+id, func(record rpcRecord) bool {
		c.seen = append(c.seen, record)
		if record["type"] == "response" && record["id"] == id {
			response = record
			return true
		}
		return false
	})
	if response["success"] != true {
		c.t.Fatalf("%v: %v\n%s", command, response, c.p.stderr.String())
	}
	return response
}

// starts is Pi's `starts` array: the marker every session_start call recorded, in order.
func (c *startOnceRPC) starts() []string {
	c.t.Helper()
	data, err := os.ReadFile(c.log)
	if err != nil {
		c.t.Fatal(err)
	}
	return slices.DeleteFunc(strings.Split(string(data), "\n"), func(line string) bool { return line == "" })
}

// streamedStartEntries is Pi's streamedStartEntries: the data of every entry_appended event for the custom entries the extension writes in session_start.
func (c *startOnceRPC) streamedStartEntries() []string {
	entries := []string{}
	for _, record := range c.seen {
		entry, _ := record["entry"].(map[string]any)
		if record["type"] == "entry_appended" && entry["type"] == "custom" && entry["customType"] == "start-marker" {
			data, _ := entry["data"].(string)
			entries = append(entries, data)
		}
	}
	return entries
}

// promptOnce runs one prompt so the session has a user message and is written to disk; it returns that message's entry id.
func (c *startOnceRPC) promptOnce() string {
	c.t.Helper()
	c.send(map[string]any{"type": "prompt", "message": "reply with exactly: first"})
	c.p.await("agent_settled", func(record rpcRecord) bool {
		c.seen = append(c.seen, record)
		return record["type"] == "agent_settled"
	})
	messages, _ := c.send(map[string]any{"type": "get_fork_messages"})["data"].(map[string]any)["messages"].([]any)
	if len(messages) == 0 {
		c.t.Fatal("the session has no user message to fork from")
	}
	entryID, _ := messages[0].(map[string]any)["entryId"].(string)
	return entryID
}

// sessionFile is the current session's file, which a Session is resumed from.
func (c *startOnceRPC) sessionFile() string {
	c.t.Helper()
	file, _ := c.send(map[string]any{"type": "get_state"})["data"].(map[string]any)["sessionFile"].(string)
	if file == "" {
		c.t.Fatal("the session has no file")
	}
	return file
}

// expectOneStart is Pi's expectOneStart: the replacing command ran session_start once and streamed the entry that handler appended.
func (c *startOnceRPC) expectOneStart(command map[string]any, reason string) {
	c.t.Helper()
	before := len(c.starts())
	c.send(command)
	marker := fmt.Sprintf("%s:%d", reason, before)
	if got := c.starts()[before:]; !slices.Equal(got, []string{marker}) {
		c.t.Fatalf("%v ran session_start %q, want [%q]", command["type"], got, marker)
	}
	var streamed []string
	for _, entry := range c.streamedStartEntries() {
		if entry == marker {
			streamed = append(streamed, entry)
		}
	}
	if !slices.Equal(streamed, []string{marker}) {
		c.t.Fatalf("%v streamed %q for the entry its session_start appended, want [%q]\n%s", command["type"], streamed, marker, c.p.stderr.String())
	}
}
