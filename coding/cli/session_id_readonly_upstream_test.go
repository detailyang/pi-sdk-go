package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func persistReadonlyIDSession(t *testing.T, session *codingagent.Session, content string) {
	t.Helper()
	for _, message := range []agent.AgentMessage{
		// The raw carrier preserves the upstream fixture's string-valued user content.
		{Custom: map[string]any{"role": "user", "content": content, "timestamp": time.Now().UnixMilli()}},
		{Assistant: &agent.AssistantMessage{Role: agent.RoleAssistant, Content: []ai.AssistantContentBlock{ai.TextContent{Text: "persisted"}}, API: "anthropic-messages", Provider: "anthropic", ModelID: "test", Usage: &ai.Usage{Input: 1, Output: 1, TotalTokens: 2}, StopReason: ai.StopReasonStop, Timestamp: time.Now().UnixMilli()}},
	} {
		if _, err := session.AppendMessage(message); err != nil {
			t.Fatal(err)
		}
	}
}

// Go splits createSessionManager between startup selection and Runtime.New. Drive both production stages, including the same option conversion main uses.
func openReadonlyIDSession(t *testing.T, flags Args, cwd, dir string) (*coding.Session, error) {
	t.Helper()
	selection, err := resolveStartupSessionSelection(flags, cwd, dir)
	if err != nil {
		return nil, err
	}
	services, err := coding.CreateAgentSessionServices(coding.CreateAgentSessionServicesOptions{CWD: selection.runtimeCWD, AgentDir: filepath.Join(t.TempDir(), "agent")})
	if err != nil {
		return nil, err
	}
	runtime, err := coding.NewRuntime(coding.RuntimeOptions{Services: services})
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() {
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	})
	options := selection.startOptions(flags)
	options.SkipBuiltinTools = true
	session, err := runtime.New(options)
	if err != nil {
		return nil, err
	}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for range session.Events() {
		}
	}()
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
		<-drained
	})
	return session, nil
}

func readonlyIDFixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	cwd := filepath.Join(root, "project")
	if err := os.Mkdir(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	return canonicalStartupDir(cwd), filepath.Join(root, "sessions")
}
