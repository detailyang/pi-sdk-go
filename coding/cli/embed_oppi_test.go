// SPDX-License-Identifier: MIT

package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/oppi"
)

// A session with the Oppi extension sends its prompt and tools, and its bash runs with the session's environment.
func TestEmbeddedSessionWithOppi(t *testing.T) {
	model := newEmbedModel(t)
	var mu sync.Mutex
	var requests []string
	serve := model.Config.Handler
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		requests = append(requests, string(body))
		mu.Unlock()
		r.Body = http.NoBody
		forward := r.Clone(r.Context())
		forward.Body = readCloser{strings.NewReader(string(body))}
		serve.ServeHTTP(w, forward)
	}))
	t.Cleanup(front.Close)
	const ours = "You are an autonomous coding agent working in a terminal."
	for _, c := range []struct {
		name    string
		options oppi.Options
		args    []string
		prompt  bool
	}{
		{"default", oppi.Options{}, nil, true},
		{"kept prompt", oppi.Options{KeepSystemPrompt: true}, nil, false},
		{"custom prompt", oppi.Options{}, []string{"--system-prompt", "Be brief."}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			mu.Lock()
			requests = nil
			mu.Unlock()
			cwd := t.TempDir()
			c2 := startEmbeddedClient(t, t.Context(), EmbeddedSession{
				Args: append([]string{"--model", "fake/m", "--no-session"}, c.args...), CWD: cwd, AgentDir: embedAgentDir(t, front.URL), Env: embedEnv("k", "me"),
				Extensions: []extension.InlineExtension{oppi.Extension(c.options)},
			})
			answer := c2.ask("run: echo $WHO in $PWD; exit 4")
			if want := fmt.Sprintf("echo:me in %s\n[exit code 4]", cwd); answer != want {
				t.Errorf("answer %q, want %q; stderr: %s", answer, want, c2.stderr)
			}
			if err := c2.close(); err != nil {
				t.Error(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(requests) != 2 {
				t.Fatalf("%d requests, want 2", len(requests))
			}
			for i, request := range requests { // the prompt also holds for the second turn of the run
				if got := strings.Contains(request, ours); got != c.prompt {
					t.Errorf("request %d has Oppi's prompt: %v, want %v\n%s", i, got, c.prompt, request)
				}
				if !strings.Contains(request, "most background jobs") || !strings.Contains(request, "The result shows the changed lines.") {
					t.Errorf("request %d does not declare Oppi's tools", i)
				}
			}
		})
	}
}

type readCloser struct{ *strings.Reader }

func (readCloser) Close() error { return nil }
