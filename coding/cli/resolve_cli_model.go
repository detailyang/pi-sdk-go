package cli

// Ports packages/coding-agent/src/core/model-resolver.ts

import "github.com/Pi-in-Go/PiG/internal/codingagent"

// ResolveCliModelResult is the shared model-selection result used by CLI and auth commands.
type ResolveCliModelResult = codingagent.ResolveCliModelResult

func modelsAreEqual(a, b codingagent.RuntimeModel) bool {
	return a.Provider == b.Provider && a.ID == b.ID
}
