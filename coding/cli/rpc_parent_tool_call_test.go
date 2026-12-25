package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
)

// Pi's RPC records of a nested tool call name the call that made it (agent-session.ts:182-189), so that a client can tell it from the model's own.
func TestRPCToolEventsNameTheirParent(t *testing.T) {
	args := json.RawMessage("{}")
	for _, parent := range []string{"", "call_1"} {
		for _, event := range []agent.AgentEvent{
			agent.ToolExecutionStartEvent{ToolCallID: "call_1/1", ToolName: "bash", Args: args, ParentToolCallID: parent},
			agent.ToolExecutionUpdateEvent{ToolCallID: "call_1/1", ToolName: "bash", Args: args, ParentToolCallID: parent},
			agent.ToolExecutionEndEvent{ToolCallID: "call_1/1", ToolName: "bash", ParentToolCallID: parent},
		} {
			records, err := rpcAgentEvent(event)
			if err != nil || len(records) != 1 {
				t.Fatalf("%T: %v, %v", event, records, err)
			}
			line, err := json.Marshal(records[0])
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(string(line), `"parentToolCallId":"call_1"`); got != (parent != "") {
				t.Errorf("parent %q: %s", parent, line)
			}
		}
	}
}
