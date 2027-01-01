package cli

// Ports packages/coding-agent/src/core/model-resolver.ts

import (
	"context"
	"fmt"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// ─── Model Resolution ─────────────────────────────────────────────────────────

// buildModelFromRef resolves the startup model with resolveStartupModelEntry
// and builds it with coding.BuildModelFromEntry, the constructor /model uses.
func buildModelFromRef(ctx context.Context, providerID, modelID string, services *coding.AgentSessionServices) (*ai.Model, error) {
	return buildModelFromRefWithRuntimeModel(ctx, providerID, modelID, services.ModelRuntime().GetModel(providerID, modelID), services)
}

func buildModelFromRefWithRuntimeModel(ctx context.Context, providerID, modelID string, runtimeModel *ai.Model, services *coding.AgentSessionServices) (*ai.Model, error) {
	registry := services.Registry().ModelRegistry
	// A virtual model is a catalog entry of the model runtime, not of the registry (model-runtime.ts:285-293).
	if coding.IsVirtualModel(runtimeModel) {
		return runtimeModel, nil
	}
	if model := coding.BuildNativeModel(registry, providerID, modelID); model != nil {
		return model, nil
	}
	if registry.GetProvider(providerID) != nil {
		if runtimeModel == nil {
			return nil, fmt.Errorf("model not found: %s/%s", providerID, modelID)
		}
		return runtimeModel, nil
	}
	entry := resolveStartupModelEntry(providerID, modelID, registry)

	// Radius runtime keys are in-memory metadata; the shared builder owns stored credential reads and refresh.
	if _, radius := registry.RadiusOAuth(providerID); radius {
		if key, ok := registry.RuntimeAPIKey(providerID); ok && key != "" {
			entry.APIKey = key
		}
	}
	return coding.BuildModelFromEntry(providerID, modelID, entry, services)
}

// resolveStartupModelEntry resolves a model by provider and id: the remote
// catalog's record, else the bundled catalog's, else the registry entry (a
// models.json or registered definition, or the provider's settings alone for
// an id nothing defines). An id no catalog carries that `--model` named is
// not resolved here: startup builds the resolver's copy of one of the
// provider's models (coding.BuildFallbackModel).
func resolveStartupModelEntry(providerID, modelID string, registry *codingagent.ModelRegistry) codingagent.ModelEntry {
	if remote, ok := registry.ResolveRemoteCatalogModel(providerID, modelID); ok {
		return remote
	}
	if generated, ok := ai.LookupModelExact(providerID + "/" + modelID); ok {
		return registry.ResolveGeneratedModel(providerID, modelID, generated)
	}
	entry, _ := registry.Resolve(providerID, modelID)
	return entry
}

// agentDirForModel returns the path passed to NewAuthStorage. We don't have
// flag context inside buildModel, so we re-resolve from the env and default.
// (Honors --agent-dir indirectly via the global resolved at startup.)
var agentDirForModelOverride string

// listModelsTimeout is main.ts:951's AbortSignal.timeout(15_000).
const listModelsTimeout = 15 * time.Second // upstream: coding-agent/src/main.ts:main
