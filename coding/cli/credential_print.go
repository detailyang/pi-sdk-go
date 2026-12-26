package cli

// Mirrors upstream packages/coding-agent/src/cli/credential-print.ts.

import (
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

const defaultBearerTokenMinExpiryMs = float64(30 * 60_000)

type printableProvider struct {
	id    string
	model *codingagent.RuntimeModel
}

type printedCredential struct {
	providerID string
	value      string
}
