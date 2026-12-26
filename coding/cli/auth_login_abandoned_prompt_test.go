package cli

// pi: packages/coding-agent/src/cli/auth-terminal.ts (readSecret: finish() runs inside the abort listener, before anything else sees the abort)

import (
	"context"
	"slices"
	"sync"

	"github.com/Pi-in-Go/PiG/ai"
)

// abandonedSecretTerminal is a terminal whose secret prompt hands the terminal back only when the test lets it: a prompt goroutine that the scheduler has not run
// since the abort. Its events are what reaches the terminal, in order.
type abandonedSecretTerminal struct {
	*scriptedTerminal
	prompting chan struct{}
	release   chan struct{}

	mu     sync.Mutex
	events []string
}

func newAbandonedSecretTerminal() *abandonedSecretTerminal {
	return &abandonedSecretTerminal{scriptedTerminal: newScriptedTerminal(), prompting: make(chan struct{}), release: make(chan struct{})}
}

func (t *abandonedSecretTerminal) record(event string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.events = append(t.events, event)
}

func (t *abandonedSecretTerminal) recorded() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.events)
}

// Secret is readSecret as the abandoned goroutine runs it: raw from the prompt on, the restore and the newline of finish() once ctx ends and the goroutine runs.
func (t *abandonedSecretTerminal) Secret(ctx context.Context, _ string) (string, error) {
	close(t.prompting)
	<-ctx.Done()
	<-t.release
	t.record("restore")
	t.record("\n")
	return "", errLoginCancelled
}

func (t *abandonedSecretTerminal) Error(line string) { t.record(line) }

// abandoningLogin is a model runtime's Login as ai.awaitModelsOperation runs it (ai/models_runtime.go:167-185): the login, and the prompt it asks, run on a goroutine of
// their own, and the call returns the moment ctx ends, without waiting for that goroutine (Pi's raceWithAbortSignal).
func abandoningLogin(ctx context.Context, _ string, _ ai.AuthType, interaction ai.AuthInteraction, _ ...ai.LoginOptions) (ai.Credential, error) {
	prompted := make(chan error, 1)
	go func() {
		_, err := interaction.Prompt(ctx, ai.AuthSecretPrompt{Message: "Enter Login Test API key"})
		prompted <- err
	}()
	select {
	case err := <-prompted:
		return ai.Credential{}, err
	case <-ctx.Done():
		return ai.Credential{}, context.Cause(ctx)
	}
}
