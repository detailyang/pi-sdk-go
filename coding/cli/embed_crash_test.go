// SPDX-License-Identifier: MIT

//go:build linux

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/crash"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// crashSessions runs a session that the test makes panic beside one that must not notice.
type crashSessions struct {
	t               *testing.T
	agentDir, dir   string
	victim, witness *embedClient
}

func (s *crashSessions) options(id string, extensions ...extension.InlineExtension) EmbeddedSession {
	return EmbeddedSession{
		Args: []string{"--model", "fake/m", "--session-dir", filepath.Join(s.dir, "sessions"), "--session-id", id},
		CWD:  s.dir, AgentDir: s.agentDir, Env: embedEnv("k", id), Extensions: extensions,
	}
}

func startCrashSessions(t *testing.T, extensions ...extension.InlineExtension) *crashSessions {
	s := &crashSessions{t: t, agentDir: embedAgentDir(t, newEmbedModel(t).URL), dir: t.TempDir()}
	s.witness = startEmbeddedClient(t, t.Context(), s.options("witness"))
	s.victim = startEmbeddedClient(t, t.Context(), s.options("victim", extensions...))
	for _, c := range []*embedClient{s.witness, s.victim} {
		if answer := c.ask("before"); answer != "echo:before" {
			t.Fatalf("answer = %q; stderr: %s", answer, c.stderr)
		}
	}
	return s
}

// crashed waits for the victim's end and checks that it says what happened, that the witness works on, and that the victim goes on from its transcript.
func (s *crashSessions) crashed(want string) {
	s.t.Helper()
	select {
	case err := <-s.victim.done:
		if _, ok := errors.AsType[*SessionCrash](err); !ok || !strings.Contains(err.Error(), want) {
			s.t.Errorf("the session ended with %v, want a crash with %q", err, want)
		}
	case <-time.After(testbudget.Wait(s.t)):
		s.t.Fatal("the session did not end")
	}
	s.unharmed()
	resumed := startEmbeddedClient(s.t, s.t.Context(), s.options("victim"))
	// system, "before", its answer, "count"; a prompt that the panic cut off may stand before it.
	if answer := resumed.ask("count"); !strings.HasPrefix(answer, "messages:") || answer < "messages:4" {
		s.t.Errorf("the resumed session answered %q", answer)
	}
	if err := resumed.close(); err != nil {
		s.t.Error(err)
	}
}

func (s *crashSessions) unharmed() {
	s.t.Helper()
	if answer := s.witness.ask("after"); answer != "echo:after" {
		s.t.Errorf("the other session answered %q", answer)
	}
}

// inSession runs fn on a goroutine of the session, when it starts.
func inSession(fn func(context.Context)) extension.InlineExtension {
	return extension.NamedInlineExtension{Name: "saboteur", Factory: func(pi extension.API) error {
		pi.RegisterCommand("sabotage", extension.CommandOptions{Handler: func(ctx context.Context, _ string) error { fn(ctx); return nil }})
		return nil
	}}
}

func (s *crashSessions) sabotage() {
	s.victim.send(map[string]any{"id": "s", "type": "prompt", "message": "/sabotage"})
}

func TestACrashInABackgroundGoroutineEndsOnlyItsSession(t *testing.T) {
	for name, start := range map[string]func(){
		"goroutine": func() { go func() { defer crash.Recover(); panic("boom") }() },
		"timer":     func() { crash.AfterFunc(time.Millisecond, func() { panic("boom") }) },
		"nil map":   func() { go func() { defer crash.Recover(); var boom map[string]int; boom["boom"]++ }() }, //nolint:staticcheck // the runtime error is the point
	} {
		t.Run(name, func(t *testing.T) {
			s := startCrashSessions(t, inSession(func(context.Context) { start() }))
			s.sabotage()
			want := "boom"
			if name == "nil map" {
				want = "nil map"
			}
			s.crashed(want)
		})
	}
}

// A session whose own cleanup hangs on what the panic left locked is given up on, and cannot write to the transcript that its next run owns.
func TestACrashedSessionThatHangsIsAbandoned(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	s := startCrashSessions(t, extension.NamedInlineExtension{Name: "saboteur", Factory: func(pi extension.API) error {
		pi.OnSessionShutdown(func(context.Context, extension.SessionShutdownEvent) error { <-release; return nil })
		pi.RegisterCommand("sabotage", extension.CommandOptions{Handler: func(context.Context, string) error {
			go func() { defer crash.Recover(); panic("boom") }()
			return nil
		}})
		return nil
	}})
	s.sabotage()
	s.crashed("boom")
}

func TestAPanicInACallIsTheCallsError(t *testing.T) {
	s := startCrashSessions(t, extension.NamedInlineExtension{Name: "saboteur", Factory: func(pi extension.API) error {
		pi.OnInput(func(_ context.Context, e extension.InputEvent) (extension.InputEventResult, error) {
			if e.Text == "handler" {
				panic("boom")
			}
			return extension.InputEventResultContinue{}, nil
		})
		return nil
	}})
	if answer := s.victim.ask("handler"); answer != "echo:handler" {
		t.Errorf("after a handler panicked the session answered %q", answer)
	}
	if answer := s.victim.ask("still here"); answer != "echo:still here" {
		t.Errorf("answer = %q", answer)
	}
	s.unharmed()
}

func TestACrashInATerminalEndsOnlyItsSession(t *testing.T) {
	model := newEmbedModel(t)
	agentDir := embedAgentDir(t, model.URL)
	start := func(id string) *embedScreen {
		dir, ready := filepath.Join(agentDir, "cwd-"+id), make(chan struct{})
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		s := startEmbeddedTerminal(t, EmbeddedSession{
			Args: []string{"--model", "fake/m", "--session-dir", filepath.Join(agentDir, "s-"+id), "--session-id", id}, CWD: dir, AgentDir: agentDir, Env: embedEnv("k", id),
			Extensions: []extension.InlineExtension{embedReady(ready), inSession(func(context.Context) {
				go func() { defer crash.Recover(); panic("boom") }()
			})},
		})
		select {
		case <-ready:
		case err := <-s.done:
			t.Fatalf("ended early: %v; stderr: %s", err, s.stderr)
		}
		return s
	}
	witness, victim := start("witness"), start("victim")
	victim.enter("before")
	victim.see("echo:before")
	victim.enter("/sabotage")
	err := victim.wait()
	if _, ok := errors.AsType[*SessionCrash](err); !ok || !strings.Contains(err.Error(), "boom") {
		t.Errorf("the session ended with %v", err)
	}
	if !strings.Contains(victim.stderr.String(), "boom") {
		t.Errorf("stderr: %s", victim.stderr)
	}
	witness.enter("after")
	witness.see("echo:after")
	resumed := start("victim")
	resumed.see("echo:before")
	resumed.enter("count")
	resumed.see("messages:")
}

// crashMCP is an MCP server over stdio with one tool.
const crashMCP = `import json,sys
for line in sys.stdin:
    m=json.loads(line)
    if "id" not in m: continue
    r={"initialize":{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},"serverInfo":{"name":"s","version":"1"}},
       "tools/list":{"tools":[{"name":"t","description":"t","inputSchema":{"type":"object"}}]},
       "tools/call":{"content":[{"type":"text","text":"from mcp"}]}}.get(m["method"])
    print(json.dumps({"jsonrpc":"2.0","id":m["id"],**({"result":r} if r else {"error":{"code":-32601,"message":"no"}})}),flush=True)
`

// awaitRecord is false when the session ends first.
func awaitRecord(c *embedClient, match func(map[string]any) bool) bool {
	c.t.Helper()
	timeout := time.After(testbudget.Wait(c.t))
	var last []string
	for {
		select {
		case record, ok := <-c.records:
			if !ok {
				return false
			}
			if match(record) {
				return true
			}
			line, _ := json.Marshal(record)
			last = append(last, string(line[:min(len(line), 300)]))
		case <-timeout:
			c.t.Errorf("the session stopped answering after:\n%s\nstderr: %s", strings.Join(last[max(0, len(last)-12):], "\n"), c.stderr)
			return false
		}
	}
}

// TestEveryKindOfGoroutineMayCrash uses a session with a shell, an MCP server, a compaction and a provider, notes which guarded goroutines the engine
// starts for it, and then makes one of each panic in a session of its own.
func TestEveryKindOfGoroutineMayCrash(t *testing.T) {
	model := newEmbedModel(t)
	start := func(t *testing.T, dir, id string) *embedClient {
		// Each has an agent directory of its own, so that no session finds the work of another done.
		agentDir := filepath.Join(dir, "agent")
		if _, err := os.Stat(agentDir); err != nil {
			if err := os.Rename(embedAgentDir(t, model.URL), agentDir); err != nil {
				t.Fatal(err)
			}
			server := filepath.Join(agentDir, "server.py")
			config, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"s": map[string]any{"command": "python3", "args": []string{server}}}})
			if err := errors.Join(os.WriteFile(server, []byte(crashMCP), 0o600), os.WriteFile(filepath.Join(agentDir, "mcp.json"), config, 0o600)); err != nil {
				t.Fatal(err)
			}
		}
		return startEmbeddedClient(t, t.Context(), EmbeddedSession{
			Args: []string{"--model", "fake/m", "--session-dir", filepath.Join(dir, "sessions"), "--session-id", id}, CWD: dir, AgentDir: agentDir, Env: embedEnv("k", id),
		})
	}
	// use takes the session through its work, until it ends or everything is done.
	use := func(c *embedClient) {
		for i, command := range []map[string]any{
			{"type": "prompt", "message": "hello"},
			{"type": "prompt", "message": "run: echo shell; sleep 0.1; echo more"},
			{"type": "bash", "command": "echo direct"},
			{"type": "compact"},
			{"type": "get_available_models"},
			{"type": "prompt", "message": "again"},
		} {
			id := fmt.Sprintf("u%d", i)
			command["id"] = id
			line, _ := json.Marshal(command)
			if _, err := c.in.Write(append(line, '\n')); err != nil {
				return
			}
			if !awaitRecord(c, func(record map[string]any) bool {
				return command["type"] == "prompt" && record["type"] == "agent_settled" || command["type"] != "prompt" && record["id"] == id
			}) {
				break
			}
		}
		_ = c.in.Close()
	}

	var mu sync.Mutex
	seen := map[string]bool{}
	restore := crash.SetFault(func(site string) bool {
		mu.Lock()
		defer mu.Unlock()
		if crash.Current() != nil {
			seen[site] = true
		}
		return false
	})
	probe := start(t, t.TempDir(), "probe")
	use(probe)
	if err := probe.close(); err != nil {
		t.Errorf("the probe ended with %v; stderr: %s", err, probe.stderr)
	}
	restore()
	mu.Lock()
	sites := slices.Sorted(maps.Keys(seen))
	mu.Unlock()
	t.Logf("%d kinds of goroutine:\n%s", len(sites), strings.Join(sites, "\n"))
	for _, needed := range []string{"mcp.", "mcpext.", "ai.", "agent.", "coding.", "codingagent.", "tools.", "cli."} {
		if !slices.ContainsFunc(sites, func(site string) bool { return strings.HasPrefix(site, needed) }) {
			t.Errorf("no goroutine of %s took part", needed)
		}
	}

	witness := start(t, t.TempDir(), "witness")
	var missed []string
	for _, site := range sites {
		t.Run(site, func(t *testing.T) {
			dir := t.TempDir()
			var struck atomic.Pointer[crash.Scope]
			restore := crash.SetFault(func(at string) bool {
				scope := crash.Current() // the witness idles meanwhile, so it is the victim's
				return at == site && scope != nil && struck.CompareAndSwap(nil, scope)
			})
			defer restore()
			victim := start(t, dir, "victim")
			use(victim)
			select {
			case err := <-victim.done:
				_, crashed := errors.AsType[*SessionCrash](err)
				switch {
				case struck.Load() == nil:
					missed = append(missed, site)
				case !crashed && err != nil, crashed && !strings.Contains(err.Error(), "injected into "+site):
					t.Errorf("the session ended with %v", err)
				}
				if struck.Load() != nil && !crashed {
					t.Log("it ended after its session")
				}
			case <-time.After(testbudget.Wait(t)):
				t.Fatal("the session did not end")
			}
			restore()
			if answer := witness.ask("alive"); answer != "echo:alive" {
				t.Fatalf("the other session answered %q; stderr: %s", answer, witness.stderr)
			}
			resumed := start(t, dir, "victim")
			if answer := resumed.ask("back"); answer != "echo:back" {
				t.Errorf("the resumed session answered %q; stderr: %s", answer, resumed.stderr)
			}
			if err := resumed.close(); err != nil {
				t.Error(err)
			}
		})
	}
	// Which goroutines a run needs depends on timing, a little.
	if len(missed) > len(sites)/5 {
		t.Errorf("%d of %d did not run: %v", len(missed), len(sites), missed)
	}
	t.Logf("not reached: %v", missed)
}

// crashExtension is an extension that runs in a process of its own.
const crashExtension = `import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
export default function (pi: ExtensionAPI) {
	pi.on("agent_start", async () => {});
	pi.registerCommand("remote", { handler: async (_args, ctx) => { ctx.ui.notify("remote ran"); } });
}
`

// TestEveryKindOfGoroutineOfATerminalMayCrash is TestEveryKindOfGoroutineMayCrash for an interactive session, with an extension in a process of its own.
func TestEveryKindOfGoroutineOfATerminalMayCrash(t *testing.T) {
	model := newEmbedModel(t)
	start := func(t *testing.T, dir, id string) *embedScreen {
		agentDir, cwd, ready := filepath.Join(dir, "agent"), filepath.Join(dir, "cwd"), make(chan struct{})
		if _, err := os.Stat(agentDir); err != nil {
			if err := errors.Join(os.Rename(embedAgentDir(t, model.URL), agentDir), os.MkdirAll(filepath.Join(agentDir, "extensions"), 0o755), os.MkdirAll(cwd, 0o755),
				os.WriteFile(filepath.Join(agentDir, "extensions", "remote.ts"), []byte(crashExtension), 0o600)); err != nil {
				t.Fatal(err)
			}
		}
		s := startEmbeddedTerminal(t, EmbeddedSession{
			Args: []string{"--model", "fake/m", "--session-dir", filepath.Join(dir, "sessions"), "--session-id", id}, CWD: cwd, AgentDir: agentDir, Env: append(embedEnv("k", id), "PI_OFFLINE=1", "PIG_NO_SPLASH=1"),
			Extensions: []extension.InlineExtension{embedReady(ready)},
		})
		// A prompt entered before session_start is refused: "Startup is still in progress". A session that a fault ends may never get there.
		select {
		case <-ready:
		case err := <-s.done:
			s.done <- err
		case <-time.After(testbudget.Wait(t)):
			t.Errorf("no session_start; the terminal ends with %q", s.text())
		}
		return s
	}
	// shows is see for a session that may end first.
	shows := func(t *testing.T, s *embedScreen, want string) bool {
		t.Helper()
		for deadline := time.Now().Add(testbudget.Wait(t)); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if strings.Contains(s.text(), want) {
				return true
			}
			select {
			case err := <-s.done:
				s.done <- err
				return false
			default:
			}
		}
		text := s.text()
		t.Errorf("the terminal never showed %q; it ends with %q; stderr: %s", want, text[max(0, len(text)-600):], s.stderr)
		return false
	}
	use := func(t *testing.T, s *embedScreen) {
		if !shows(t, s, "/128k") {
			return
		}
		for _, step := range [][2]string{{"hello", "echo:hello"}, {"run: echo sh$((1+1))ell", "sh2ell"}, {"/remote", "remote ran"}, {"! echo di$((1+1))rect", "di2rect"}} {
			_, _ = s.ptmx.WriteString(step[0])
			time.Sleep(50 * time.Millisecond)
			_, _ = s.ptmx.WriteString("\r")
			if !shows(t, s, step[1]) {
				return
			}
		}
		_, _ = s.ptmx.WriteString("/quit")
		time.Sleep(50 * time.Millisecond)
		_, _ = s.ptmx.WriteString("\r")
	}

	var mu sync.Mutex
	seen := map[string]bool{}
	restore := crash.SetFault(func(site string) bool {
		mu.Lock()
		defer mu.Unlock()
		if crash.Current() != nil {
			seen[site] = true
		}
		return false
	})
	probe := start(t, t.TempDir(), "probe")
	use(t, probe)
	if err := probe.wait(); err != nil {
		t.Errorf("the probe ended with %v; stderr: %s", err, probe.stderr)
	}
	restore()
	mu.Lock()
	sites := slices.Sorted(maps.Keys(seen))
	mu.Unlock()
	t.Logf("%d kinds of goroutine:\n%s", len(sites), strings.Join(sites, "\n"))
	for _, needed := range []string{"tui.", "subprocess.", "codingagent.(*InteractiveMode)"} {
		if !slices.ContainsFunc(sites, func(site string) bool { return strings.HasPrefix(site, needed) }) {
			t.Errorf("no goroutine of %s took part", needed)
		}
	}

	// The witness's screen may tick while it idles, so its scope is told apart.
	var witnessScope atomic.Pointer[crash.Scope]
	restore = crash.SetFault(func(string) bool { witnessScope.CompareAndSwap(nil, crash.Current()); return false })
	witness := start(t, t.TempDir(), "witness")
	witness.see("/128k")
	restore()
	var missed []string
	for i, site := range sites {
		t.Run(site, func(t *testing.T) {
			dir := t.TempDir()
			var struck atomic.Pointer[crash.Scope]
			restore := crash.SetFault(func(at string) bool {
				scope := crash.Current()
				return at == site && scope != nil && scope != witnessScope.Load() && struck.CompareAndSwap(nil, scope)
			})
			defer restore()
			victim := start(t, dir, "victim")
			use(t, victim)
			err := victim.wait()
			_, crashed := errors.AsType[*SessionCrash](err)
			switch {
			case struck.Load() == nil:
				missed = append(missed, site)
			case !crashed && err != nil, crashed && !strings.Contains(err.Error(), "injected into "+site):
				t.Errorf("the session ended with %v", err)
			case !crashed:
				t.Log("it ended after its session")
			}
			restore()
			witness.enter(fmt.Sprintf("alive-%d", i))
			witness.see(fmt.Sprintf("echo:alive-%d", i))
			resumed := start(t, dir, "victim")
			resumed.see("/128k")
			resumed.enter("back")
			resumed.see("echo:back")
			resumed.enter("/quit")
			if err := resumed.wait(); err != nil {
				t.Errorf("the resumed session ended with %v; stderr: %s", err, resumed.stderr)
			}
		})
	}
	if len(missed) > len(sites)/5 {
		t.Errorf("%d of %d did not run: %v", len(missed), len(sites), missed)
	}
	t.Logf("not reached: %v", missed)
}
