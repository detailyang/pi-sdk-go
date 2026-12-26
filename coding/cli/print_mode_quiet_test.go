package cli

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
)

// quietPrintFaux streams one write call in 16-byte deltas and then a closing text, with a fixed timestamp so two runs
// can be compared. Each chunk waits for a timer, so the state an update carries does not depend on how many reactions
// its consumers take (JSON mode awaits stdout per event; text mode does not).
func quietPrintFaux() *ai.FauxProviderHandle {
	size := 4
	timestamp := int64(1_700_000_000_000)
	faux := ai.NewFauxProvider(ai.FauxConfig{TokensPerSecond: 1_000_000, TokenSize: &ai.FauxTokenSize{Min: &size, Max: &size}, Models: []ai.FauxModelDefinition{{ID: "faux-1", ContextWindow: 1_000_000, MaxTokens: 100_000}}})
	faux.SetResponses([]ai.FauxResponseStep{
		ai.FauxStaticStep(ai.FauxResponse{Timestamp: &timestamp, StopReason: string(ai.StopReasonToolUse), Content: []ai.FauxContentBlock{
			ai.FauxText("writing it"),
			ai.FauxToolCall("write", map[string]any{"path": "out.txt", "content": strings.Repeat("streamed text ", 80)}, &ai.FauxToolCallOptions{ID: "call_quiet"}),
		}}),
		ai.FauxStaticStep(ai.FauxResponse{Timestamp: &timestamp, Content: []ai.FauxContentBlock{ai.FauxText("done")}}),
	})
	return faux
}

func quietPrintServices(t *testing.T) *coding.AgentSessionServices {
	t.Helper()
	t.Setenv("PIG_HOME", t.TempDir())
	services, err := coding.CreateAgentSessionServices(coding.CreateAgentSessionServicesOptions{CWD: t.TempDir(), AgentDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(services.Close)
	return services
}
