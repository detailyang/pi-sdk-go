package cli

import (
	"testing"

	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/coding/extension"
)

// configureFauxAuth is Pi's test/suite/harness.ts withConfiguredAuth: it registers the scripted provider with its API key, so registration marks
// it configured in the availability snapshot (markProvisionallyConfigured) that prompt validation reads. The scripted Provider still serves
// requests; the registered model, under an ID no scripted model uses, only carries the provider's configuration: a registered faux-1 would replace the scripted model at session start.
func configureFauxAuth(t testing.TB, services *coding.AgentSessionServices, providerID string) {
	t.Helper()
	if err := services.Registry().RegisterExtensionProvider(providerID, extension.ProviderConfig{API: "openai-completions", APIKey: "test-key", BaseURL: "https://faux.invalid", Models: []extension.ProviderModelConfig{
		{ID: "faux-auth", Name: "faux-auth", ContextWindow: 200_000, MaxTokens: 8192, Input: []string{"text"}},
	}}); err != nil {
		t.Fatal(err)
	}
}
