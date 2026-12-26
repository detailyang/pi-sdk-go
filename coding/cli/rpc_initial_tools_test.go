package cli

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/coding"
)

func TestRPCInitialActiveToolsPreserveFullRegistry(t *testing.T) {
	t.Setenv("PIG_HOME", t.TempDir())
	services, err := coding.CreateAgentSessionServices(coding.CreateAgentSessionServicesOptions{CWD: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	session, err := coding.NewSession(services, coding.SessionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	}()
	names := func(tools []agent.AgentTool) []string {
		out := make([]string, 0, len(tools))
		for _, tool := range tools {
			out = append(out, tool.Name())
		}
		return out
	}
	registeredNames := func() []string {
		var out []string
		for _, tool := range session.GetAllTools() {
			out = append(out, tool.Name)
		}
		return out
	}
	registered := registeredNames()
	defaults := []string{"read", "bash", "edit", "write"}
	session.SetActiveToolsByName(defaults)
	if got := names(session.Agent().Tools()); !slices.Equal(got, defaults) {
		t.Fatalf("active %v", got)
	}
	if got := registeredNames(); !slices.Equal(got, registered) || !slices.Contains(got, "grep") {
		t.Fatalf("registry shrunk: %v", got)
	}
	session.SetActiveToolsByName([]string{"grep", "find", "ls"})
	if got := names(session.Agent().Tools()); !slices.Equal(got, []string{"grep", "find", "ls"}) {
		t.Fatalf("registered tools unavailable: %v", got)
	}
	if len(session.Messages()) != 0 {
		t.Fatal("startup tool selection persisted a system message")
	}
}
