package cli

// pi: packages/coding-agent/src/cli/list-models.ts

import (
	"testing"

	"github.com/Pi-in-Go/PiG/coding"
)

func listModelsServices(t *testing.T, agentDir string) *coding.AgentSessionServices {
	t.Helper()
	t.Setenv("PIG_HOME", t.TempDir())
	services, err := coding.CreateAgentSessionServices(coding.CreateAgentSessionServicesOptions{CWD: t.TempDir(), AgentDir: agentDir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(services.Close)
	return services
}
