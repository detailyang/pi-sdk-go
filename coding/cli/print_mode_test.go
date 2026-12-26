package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/coding/extension"
)

// printModeTestHost builds a print-mode runtime whose session talks to
// provider in fresh, isolated directories.
func printModeTestHost(t testing.TB, provider ai.Provider, tools ...agent.AgentTool) printModeRuntime {
	t.Helper()
	services, err := coding.CreateAgentSessionServices(coding.CreateAgentSessionServicesOptions{CWD: t.TempDir(), AgentDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	// Registration queues a local refresh that writes under AgentDir; closing the services waits for it before the directories are removed.
	t.Cleanup(services.Close)
	// AgentSession.prompt requires usable auth for the selected provider (agent-session.ts:2037-2050).
	configureFauxAuth(t, services, provider.ID())
	return printModeRuntime{
		Services: services,
		Session: coding.SessionStartOptions{
			Model: &ai.Model{
				ID: "faux-1", Provider: provider,
				ProviderMeta: ai.ProviderMetadata{ProviderID: provider.ID()},
				Capabilities: ai.ModelCapabilities{ContextWindow: 200000, MaxOutputTokens: 8192, SupportsToolUse: true},
			},
			SkipBuiltinTools: true,
			// As print_mode_build.go: the Session runs resources_discover over its resource loader.
			ResourceLoader: newCLIResourceLoader(services.CWD(), services.AgentDir()),
			ExtraTools:     tools,
			SessionDir:     t.TempDir(),
		},
	}
}

// printModeTestResult is one in-process print-mode run.
type printModeTestResult struct {
	stdout, stderr string
	err            error
}

// printTestTool is a sequential tool that always succeeds.
type printTestTool struct{}

func (printTestTool) Name() string                           { return "print_test_tool" }
func (printTestTool) Label() string                          { return "print test tool" }
func (printTestTool) ExecutionMode() agent.ToolExecutionMode { return agent.ToolModeSequential }
func (printTestTool) Schema() ai.ToolSchema {
	return ai.ToolSchema{Name: "print_test_tool", Parameters: map[string]any{"type": "object"}}
}
func (printTestTool) Execute(context.Context, string, json.RawMessage, agent.ToolUpdateCallback) (agent.AgentToolResult, error) {
	return agent.AgentToolResult{Content: []ai.ToolResultMessageContent{ai.TextContent{Text: "tool output"}}}, nil
}

func fauxSteps(responses ...ai.FauxResponse) []ai.FauxResponseStep {
	steps := make([]ai.FauxResponseStep, len(responses))
	for i, response := range responses {
		steps[i] = ai.FauxStaticStep(response)
	}
	return steps
}

func fauxTextResponse(text string) ai.FauxResponse {
	return ai.FauxResponse{Content: []ai.FauxContentBlock{ai.FauxText(text)}, StopReason: "stop"}
}

func userMessageText(message ai.UserMessage) string {
	switch content := message.Content.(type) {
	case ai.UserText:
		return string(content)
	case ai.UserContentBlocks:
		var text strings.Builder
		for _, block := range content {
			if block, ok := block.(ai.TextContent); ok {
				text.WriteString(block.Text)
			}
		}
		return text.String()
	}
	return ""
}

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
