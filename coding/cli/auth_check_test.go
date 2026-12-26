package cli

// pi: packages/coding-agent/src/cli/auth-check.ts

// Ports upstream packages/coding-agent/test/auth-check.test.ts.

import (
	"context"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// isolateAuthEnv clears the ambient credentials the built-in providers read so
// a developer's environment cannot satisfy a check.
func isolateAuthEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"OPENAI_API_KEY", "KIMI_API_KEY", "ANTHROPIC_API_KEY", "ANTHROPIC_OAUTH_TOKEN", "ANTHROPIC_AUTH_TOKEN", "COPILOT_GITHUB_TOKEN", "MISSING_AUTH_CHECK_KEY"} {
		t.Setenv(name, "")
	}
}

func createAuthTestRuntime(t *testing.T, credentials ai.CredentialStore, refreshOnCreate bool) *codingagent.RequestAuthRuntime {
	t.Helper()
	runtime, err := codingagent.NewRequestAuthRuntime(context.Background(), codingagent.RequestAuthRuntimeOptions{
		Credentials:     credentials,
		RefreshOnCreate: refreshOnCreate,
	})
	if err != nil {
		t.Fatal(err)
	}
	return runtime
}

func replaceOAuthRefresh(t *testing.T, runtime *codingagent.RequestAuthRuntime, providerID string, refresh func(context.Context, ai.Credential) (ai.Credential, error)) {
	t.Helper()
	provider := runtime.GetProvider(providerID)
	if provider == nil || provider.Auth.OAuth == nil {
		t.Fatalf("%s OAuth provider is not registered", providerID)
	}
	provider.Auth.OAuth.Refresh = refresh
}
