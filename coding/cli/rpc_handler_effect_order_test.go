package cli

import (
	"fmt"
	"slices"
	"testing"
)

// handlerEffectKinds are the host calls testdata/rpc-handler-effects.mjs makes, in the order it makes them, as RPC mode writes them (rpc-mode.ts createExtensionUIContext).
var handlerEffectKinds = []string{"notify", "setStatus", "setWidget", "setTitle", "set_editor_text"}

// handlerEffectModels is the models.json of a reasoning model that nothing is ever sent to, so that set_thinking_level changes the level.
const handlerEffectModels = `{"providers":{"probe":{"baseUrl":"http://127.0.0.1:1","apiKey":"unused","api":"openai-completions","models":[{"id":"r1","name":"R1","reasoning":true}]}}}`

type handlerEffectImplementation struct {
	name  string
	start func(t *testing.T, busyMS int) *rpcProcess
}

// handlerEffectOrder sends command, then returns the records that matter in the order RPC mode wrote them: the host effects the extension's handler made, and "reply" for the command's response.
func handlerEffectOrder(p *rpcProcess, command map[string]any) []string {
	p.t.Helper()
	awaitReady(p)
	p.sendJSON(command)
	var order []string
	p.awaitProgress(func() string { return fmt.Sprintf("the reply and the five effects of the handler (seen %v)", order) }, func(r rpcRecord) bool {
		switch {
		case r["type"] == "extension_ui_request" && slices.Contains(handlerEffectKinds, fmt.Sprint(r["method"])):
			order = append(order, fmt.Sprint(r["method"]))
		case r["type"] == "response" && r["id"] == command["id"]:
			order = append(order, "reply")
		}
		return len(order) == len(handlerEffectKinds)+1
	})
	return order
}
