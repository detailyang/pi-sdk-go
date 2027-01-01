package cli

import (
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// strippedAPIAuthCases are strippable APIs, each the only API of its catalog provider, with the environment that
// authenticates the provider.
var strippedAPIAuthCases = []struct {
	api             ai.API
	provider, model string
	env             map[string]string
}{
	{ai.APIBedrockConverseStream, "amazon-bedrock", "global.amazon.nova-2-lite-v1:0", map[string]string{"AWS_ACCESS_KEY_ID": "x", "AWS_SECRET_ACCESS_KEY": "y", "AWS_REGION": "us-east-1"}},
	{ai.APIMistralConversations, "mistral", "codestral-latest", map[string]string{"MISTRAL_API_KEY": "x"}},
}

func setStripTestEnv(t *testing.T, env map[string]string) {
	t.Helper()
	filterAllProviderEnv(t)
	t.Setenv("HOME", t.TempDir())
	for name, value := range env {
		t.Setenv(name, value)
	}
}

// Startup never selects a model of a stripped API: not as the saved default, not as the provider default of the only
// authenticated provider, and not from the --models scope. With no other authenticated provider no model is
// available; with one, the scope falls to its model.
func TestSelectStartupModelSkipsStrippedAPIModels(t *testing.T) {
	for _, tc := range strippedAPIAuthCases {
		t.Run(string(tc.api), func(t *testing.T) {
			setStripTestEnv(t, tc.env)
			settings := codingagent.Settings{DefaultProvider: tc.provider, DefaultModel: tc.model}
			selectedRef := func(options startupModelOptions) string {
				t.Helper()
				result, err := selectStartupModel(t.Context(), options, settings, testServices(t, t.TempDir()))
				switch {
				case err != nil:
					return "error: " + err.Error()
				case result.Model == nil:
					return "none: " + result.ModelFallbackMessage
				}
				return result.Model.ProviderMeta.ProviderID + "/" + result.Model.ID
			}
			catalogRef := tc.provider + "/" + tc.model
			if !pigstrip.Has(pigstrip.ListAPIs, string(tc.api)) {
				if got := selectedRef(startupModelOptions{}); got != catalogRef {
					t.Fatalf("unstripped startup selected %s, want the saved default %s", got, catalogRef)
				}
			}
			t.Cleanup(pigstrip.Strip(pigstrip.ListAPIs, string(tc.api)))
			if got, want := selectedRef(startupModelOptions{}), "none: "+codingagent.FormatNoModelsAvailableMessage(); got != want {
				t.Fatalf("startup with only stripped %s authenticated selected %q, want %q", tc.api, got, want)
			}
			t.Setenv("ANTHROPIC_API_KEY", "x")
			scope := startupModelOptions{ScopePatterns: []string{catalogRef, "anthropic/claude-haiku-4-5"}}
			if got := selectedRef(scope); got != "anthropic/claude-haiku-4-5" {
				t.Fatalf("--models %v selected %s with %s stripped, want anthropic/claude-haiku-4-5", scope.ScopePatterns, got, tc.api)
			}
		})
	}
}
