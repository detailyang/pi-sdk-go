package cli

// Ports packages/coding-agent/src/cli/auth-logout.ts

import (
	"context"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// AuthLogoutRuntime is the part of the model runtime `pig auth logout` uses.
type AuthLogoutRuntime interface {
	GetProviders() []*ai.ModelsProvider
	ListCredentials(ctx context.Context) ([]ai.CredentialInfo, error)
	Logout(ctx context.Context, id string) error
}

// AuthLogoutOptions are the dependencies of RunAuthLogout, injected so tests can capture the output.
type AuthLogoutOptions struct {
	ModelRuntime AuthLogoutRuntime
	Terminal     AuthOutput
}

var authLogoutUsage = codingagent.AppName + " auth logout <provider>"
