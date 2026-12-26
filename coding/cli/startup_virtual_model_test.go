package cli

import (
	"context"
	"reflect"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func registerRouterAuto(t *testing.T, services *coding.AgentSessionServices) {
	t.Helper()
	route := func(context.Context, extension.ModelRouteRequest) (extension.ModelRoute, error) {
		return extension.ModelRoute{}, nil
	}
	if err := services.Registry().RegisterVirtualModel(extension.VirtualModelDefinition{Provider: "router", ID: "auto", Name: "Auto", Route: route}); err != nil {
		t.Fatal(err)
	}
}

// Pi resolves --model, the saved default and the --models scope against ModelRuntime.getModels() and getAvailableSnapshot(), which list the virtual models an extension registered (model-runtime.ts:285-293, virtual-models.ts:190-227) and mark a provider of only virtual models configured (model-runtime.ts:953-958). createAgentSessionServices registers them before model resolution (agent-session-services.ts:182-193), so `--model router/auto` selects the virtual model. Pig read the registry's models, which omit them, and fuzzy-matched openrouter/openrouter/auto-beta.
func TestSelectStartupModelSelectsRegisteredVirtualModel(t *testing.T) {
	for _, tc := range []struct {
		name     string
		options  startupModelOptions
		settings codingagent.Settings
	}{
		{name: "--model provider/id", options: startupModelOptions{CLIModel: "router/auto"}},
		{name: "--provider and --model", options: startupModelOptions{CLIProvider: "router", CLIModel: "auto"}},
		{name: "--model with a thinking suffix", options: startupModelOptions{CLIModel: "router/auto:high"}},
		{name: "--models scope", options: startupModelOptions{ScopePatterns: []string{"router/auto"}}},
		{name: "saved default", settings: codingagent.Settings{DefaultProvider: "router", DefaultModel: "auto"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			services := testServices(t, t.TempDir())
			t.Cleanup(services.Close)
			registerRouterAuto(t, services)
			selected, err := selectStartupModel(t.Context(), tc.options, tc.settings, services)
			if err != nil {
				t.Fatalf("selectStartupModel: %v", err)
			}
			model := selected.Model
			if model == nil || model.ProviderMeta.ProviderID != "router" || model.ID != "auto" || !coding.IsVirtualModel(model) {
				t.Fatalf("selected %+v, want the virtual model router/auto", model)
			}
			if len(selected.Warnings) != 0 || len(selected.ScopeWarnings) != 0 || len(selected.Errors) != 0 {
				t.Fatalf("diagnostics: warnings %v, scope warnings %v, errors %v", selected.Warnings, selected.ScopeWarnings, selected.Errors)
			}
		})
	}
}

// probeRun is one binary run: its exit status, output and the records the extensions wrote.
type probeRun struct {
	exit           int
	stdout, stderr string
	records        []string
}

// Pi hands extensions the scope it resolved against modelRuntime (main.ts:803-807, agent-session.ts:3353 getScopedModels), so `--models router/auto` puts the registered virtual model in ctx.scopedModels.
func TestExtensionScopedModelsIncludeRegisteredVirtualModel(t *testing.T) {
	services := testServices(t, t.TempDir())
	t.Cleanup(services.Close)
	registerRouterAuto(t, services)
	scoped := extensionScopedModels(services, []string{"router/auto:off"})
	if len(scoped) != 1 || scoped[0].Model == nil || scoped[0].Model.ProviderMeta.ProviderID != "router" || scoped[0].Model.ID != "auto" || !coding.IsVirtualModel(scoped[0].Model) || scoped[0].ThinkingLevel != "off" {
		t.Fatalf("scope = %+v, want the virtual model router/auto at thinking off", scoped)
	}
}

// Startup selects the runtime's own catalog entry for a virtual model, the object every later lookup returns. Pi never rewrites it (virtual-models.ts:159-176 createVirtualModel builds it once at registration), so selecting a reasoning virtual model at startup must leave the entry as registered. Pig set Capabilities.MaxThinking on the shared entry, so a startup selection changed what /model, ctx.model and the RPC model list later saw.
func TestSelectStartupModelLeavesTheVirtualCatalogEntryUnchanged(t *testing.T) {
	services := testServices(t, t.TempDir())
	t.Cleanup(services.Close)
	route := func(context.Context, extension.ModelRouteRequest) (extension.ModelRoute, error) {
		return extension.ModelRoute{}, nil
	}
	if err := services.Registry().RegisterVirtualModel(extension.VirtualModelDefinition{Provider: "router", ID: "auto", Name: "Auto", ThinkingLevels: []ai.ModelThinkingLevel{ai.ThinkingOff, ai.ThinkingLow}, Route: route}); err != nil {
		t.Fatal(err)
	}
	entry := services.ModelRuntime().GetModel("router", "auto")
	before := *entry
	selected, err := selectStartupModel(t.Context(), startupModelOptions{CLIModel: "router/auto"}, codingagent.Settings{}, services)
	if err != nil {
		t.Fatalf("selectStartupModel: %v", err)
	}
	if selected.Model != entry || !selected.Model.ProviderMeta.Reasoning {
		t.Fatalf("selected %+v, want the registered reasoning virtual model", selected.Model)
	}
	if !reflect.DeepEqual(entry.Capabilities, before.Capabilities) || entry.ProviderMeta.Reasoning != before.ProviderMeta.Reasoning {
		t.Fatalf("startup rewrote the registered virtual model: capabilities %+v, reasoning %t; registered %+v, %t", entry.Capabilities, entry.ProviderMeta.Reasoning, before.Capabilities, before.ProviderMeta.Reasoning)
	}
}
