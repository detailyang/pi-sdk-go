package cli

func waitPreflightDialog(f *upstreamRPC, title string) string {
	f.p.t.Helper()
	var id string
	f.await(title, func(r rpcRecord) bool {
		if r["type"] == "response" && r["id"] == "first" {
			f.p.t.Fatalf("premature preflight response: %v", r)
		}
		if isUISelect(r, title) {
			id, _ = r["id"].(string)
		}
		return id != ""
	})
	return id
}

// errAgentAlreadyProcessingMessage is prompt()'s rejection while a run is active without streamingBehavior (agent-session.ts:2100-2102).
const errAgentAlreadyProcessingMessage = "Agent is already processing. Specify streamingBehavior ('steer' or 'followUp') to queue the message."
