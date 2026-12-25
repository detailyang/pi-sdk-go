// SPDX-License-Identifier: MIT

//go:build linux

package cli

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// An in-process extension of an interactive session has the actions a subprocess one has: ctx.compact() reports its outcome, and
// sendUserMessage with expandPromptTemplates runs an extension command, which may replace the session.
func TestInteractiveInProcessExtensionActions(t *testing.T) {
	model := newEmbedModel(t)
	cwd := t.TempDir()
	starts, contexts := make(chan string, 4), make(chan *extension.Context, 4)
	apis := make(chan extension.API, 4)
	s := startEmbeddedTerminal(t, EmbeddedSession{
		Args: []string{"--model", "fake/m", "--session-dir", filepath.Join(cwd, "s"), "--session-id", "actions"}, CWD: cwd,
		AgentDir: embedAgentDir(t, model.URL), Env: embedEnv("k", "w"),
		Extensions: []extension.InlineExtension{extension.NamedInlineExtension{Name: "actions", Factory: func(pi extension.API) error {
			pi.RegisterCommand("fresh", extension.CommandOptions{Handler: func(ctx context.Context, _ string) error {
				_, err := extension.CommandContextFromContext(ctx).NewSession(nil)
				return err
			}})
			pi.OnSessionStart(func(ctx context.Context, e extension.SessionStartEvent) error {
				apis <- pi
				contexts <- extension.FromContext(ctx)
				starts <- e.Reason
				return nil
			})
			return nil
		}}},
	})
	started := func(want string) {
		t.Helper()
		select {
		case reason := <-starts:
			if reason != want {
				t.Fatalf("session started for %q, want %q", reason, want)
			}
		case <-time.After(testbudget.Wait(t)):
			t.Fatalf("no session start for %q; screen: %q; stderr: %s", want, s.text(), s.stderr)
		}
	}
	started("startup")
	api, ctx := <-apis, <-contexts
	outcome := make(chan error, 1)
	if err := ctx.Compact(&extension.CompactOptions{
		OnComplete: func(extension.CompactionResult) { outcome <- nil },
		OnError:    func(err error) { outcome <- err },
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-outcome:
		if err == nil {
			t.Error("an empty session was compacted")
		}
	case <-time.After(testbudget.Wait(t)):
		t.Error("ctx.compact() reported nothing")
	}
	expand := true
	api.SendUserMessage("/fresh", &extension.SendUserMessageOptions{ExpandPromptTemplates: &expand})
	started("new")
}
