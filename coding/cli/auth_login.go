package cli

// Ports packages/coding-agent/src/cli/auth-login.ts

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// errLoginCancelled is the "Login cancelled" error a prompt gives when its login ends.
var errLoginCancelled = errors.New("Login cancelled")

// AuthLoginRuntime is the part of the model runtime `pig auth login` uses.
type AuthLoginRuntime interface {
	GetProviders() []*ai.ModelsProvider
	Login(ctx context.Context, id string, kind ai.AuthType, interaction ai.AuthInteraction, options ...ai.LoginOptions) (ai.Credential, error)
	Refresh(ctx context.Context, options ...ai.ModelsRefreshOptions) ai.ModelsRefreshResult
}

// AuthLoginOptions are the dependencies of RunAuthLogin, injected so tests can script the terminal.
type AuthLoginOptions struct {
	ModelRuntime AuthLoginRuntime
	Terminal     LoginTerminal
	AgentDir     string
	CWD          string
	GetDeviceID  func() string
}

var authLoginUsage = codingagent.AppName + " auth login <provider> [--api-key] [--no-browser]"

// loginRequest is the parsed `pig auth login` arguments.
type loginRequest struct {
	providerRef string
	// apiKey logs in with an API key instead of an account.
	apiKey bool
	// browser opens the browser and takes the browser sign-in method without asking.
	browser bool
}

const catalogRefreshTimeout = 15 * time.Second // upstream: cli/auth-login.ts:refreshProviderCatalog

// settlingTerminal is the terminal of one login with a count of its secret prompts that were asked and have not returned. A secret prompt owns the terminal's mode
// from its raw entry to its restore, and it runs inside the login, on a goroutine of the model runtime that the runtime abandons when ctx ends (ai.awaitModelsOperation,
// Pi's raceWithAbortSignal). Pi's readSecret restores in the abort listener, which runs before the abort reaches anything else; here the restore runs on that abandoned
// goroutine, concurrent with the command's own end, which under load exited first and left the terminal raw. settle is the join: Secret is the only prompt that changes
// the terminal's mode, and it returns once ctx ends without waiting for input (readSecret restores on ctx.Done), so the wait is bounded; a second signal still ends
// the process at once (commandSignals.watch).
type settlingTerminal struct {
	LoginTerminal

	mu     sync.Mutex
	active int
	// idle is open while settle waits for active to reach zero.
	idle chan struct{}
}
