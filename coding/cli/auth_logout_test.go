package cli

// pi: packages/coding-agent/src/cli/auth-logout.ts

// Ports packages/coding-agent/test/auth-logout.test.ts

import (
	"context"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
)

// outputTerminal records the lines of an AuthOutput.
type outputTerminal struct{ lines, errors []string }

func (t *outputTerminal) Write(line string) { t.lines = append(t.lines, line) }
func (t *outputTerminal) Error(line string) { t.errors = append(t.errors, line) }

type logoutRuntimeOverride struct {
	AuthLogoutRuntime
	logout func(context.Context, string) error
}

func (o logoutRuntimeOverride) Logout(ctx context.Context, id string) error {
	if o.logout != nil {
		return o.logout(ctx, id)
	}
	return o.AuthLogoutRuntime.Logout(ctx, id)
}

func logoutOAuthCredential() ai.Credential {
	return ai.Credential{Type: ai.CredentialOAuth, Access: "access", Refresh: "refresh", Expires: time.Now().Add(time.Hour).UnixMilli()}
}
