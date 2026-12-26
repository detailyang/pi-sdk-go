package cli

import (
	"testing"
)

func awaitPlanModeCommand(t *testing.T, p *rpcProcess) {
	t.Helper()
	p.send(`{"id":"plan-commands","type":"get_commands"}`)
	p.await("Go plan-mode factory loads", func(record rpcRecord) bool {
		if !isSuccessResponse(record, "plan-commands") {
			return false
		}
		data, _ := record["data"].(map[string]any)
		commands, _ := data["commands"].([]any)
		for _, raw := range commands {
			command, _ := raw.(map[string]any)
			if command["name"] == "plan" {
				return true
			}
		}
		t.Fatalf("plan command not loaded: %v\n%s", record, p.stderr.String())
		return false
	})
}
