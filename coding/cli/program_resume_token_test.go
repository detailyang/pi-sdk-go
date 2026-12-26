// SPDX-License-Identifier: MIT

package cli

import (
	"testing"

	"github.com/Pi-in-Go/PiG/coding"
)

const (
	osc7577ChildModeEnv = "PIG_TEST_OSC7577_CHILD_MODE"
	osc7577ChildOutEnv  = "PIG_TEST_OSC7577_CHILD_OUT"
)

// resolveTestFauxModelSpec resolves the harness test-faux provider/model spec from the shared
// coding.AgentSessionServices model runtime instead of hard-coding "test-faux/faux-1".
func resolveTestFauxModelSpec(t *testing.T) string {
	t.Helper()
	t.Setenv("PIG_TEST_FAUX", "1")
	coding.EnableTestFauxProvider()
	services, err := coding.CreateAgentSessionServices(coding.CreateAgentSessionServicesOptions{
		CWD:      t.TempDir(),
		AgentDir: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("create test services: %v", err)
	}
	defer services.Close()
	models := services.ModelRuntime().GetModels("test-faux")
	if len(models) == 0 {
		t.Fatal("test-faux provider registered no models in shared test configuration")
	}
	return models[0].ProviderMeta.ProviderID + "/" + models[0].ID
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
