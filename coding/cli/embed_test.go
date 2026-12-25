// SPDX-License-Identifier: MIT

package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/sessionenv"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// embedModel is an OpenAI-compatible server. A user message "run: <command>" is answered with a bash call, and the tool's result is echoed as text.
type embedModel struct {
	*httptest.Server
	mu   sync.Mutex
	keys map[string]string // last user text -> Authorization
}

func newEmbedModel(t *testing.T) *embedModel {
	m := &embedModel{keys: map[string]string{}}
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		last := body.Messages[len(body.Messages)-1]
		text := embedText(last.Content)
		m.mu.Lock()
		m.keys[text] = r.Header.Get("Authorization")
		m.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		delta, finish := map[string]any{"content": "echo:" + text}, "stop"
		if command, ok := strings.CutPrefix(text, "run: "); ok && last.Role == "user" {
			arguments, _ := json.Marshal(map[string]string{"command": command})
			delta = map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "call_1", "type": "function", "function": map[string]any{"name": "bash", "arguments": string(arguments)}}}}
			finish = "tool_calls"
		}
		if text == "count" {
			delta = map[string]any{"content": fmt.Sprintf("messages:%d", len(body.Messages))}
		}
		for _, choice := range []map[string]any{{"index": 0, "delta": delta}, {"index": 0, "delta": map[string]any{}, "finish_reason": finish}} {
			chunk, _ := json.Marshal(map[string]any{"id": "c", "object": "chat.completion.chunk", "model": "fake", "choices": []any{choice}})
			_, _ = fmt.Fprintf(w, "data: %s\n\n", chunk)
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(m.Close)
	return m
}

func embedText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var parts []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(raw, &parts)
	for _, part := range parts {
		text += part.Text
	}
	return text
}

type embedClient struct {
	t       *testing.T
	in      *io.PipeWriter
	records chan map[string]any
	done    chan error
	stderr  *embedLog
}

type embedLog struct {
	mu sync.Mutex
	b  strings.Builder
}

func (b *embedLog) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}
func (b *embedLog) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.b.String() }

func embedAgentDir(t *testing.T, url string) string {
	t.Helper()
	dir := t.TempDir()
	models := fmt.Sprintf(`{"providers":{"fake":{"baseUrl":%q,"api":"openai-completions","apiKey":"$EMBED_KEY","models":[{"id":"m","name":"M","reasoning":false,"input":["text"],"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0},"contextWindow":128000,"maxTokens":4096}]}}}`, url+"/v1")
	if err := os.WriteFile(filepath.Join(dir, "models.json"), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func startEmbeddedClient(t *testing.T, ctx context.Context, options EmbeddedSession) *embedClient {
	t.Helper()
	SetupEmbedding(EmbedProcess{}) // the choices last for the process, whose other tests need their own
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	c := &embedClient{t: t, in: inW, records: make(chan map[string]any, 4096), done: make(chan error, 1), stderr: &embedLog{}}
	options.In, options.Out, options.Stderr = inR, outW, c.stderr
	go func() {
		err := RunEmbeddedRPC(ctx, options)
		_ = outW.Close()
		c.done <- err
	}()
	go func() {
		defer close(c.records)
		scanner := bufio.NewScanner(outR)
		scanner.Buffer(nil, 16<<20)
		for scanner.Scan() {
			var record map[string]any
			if json.Unmarshal(scanner.Bytes(), &record) == nil {
				c.records <- record
			}
		}
	}()
	t.Cleanup(func() { _ = inW.Close(); _ = outR.Close() })
	return c
}

func (c *embedClient) send(command map[string]any) {
	c.t.Helper()
	line, _ := json.Marshal(command)
	if _, err := c.in.Write(append(line, '\n')); err != nil {
		c.t.Errorf("send: %v", err)
	}
}

// until returns the first record match accepts.
func (c *embedClient) until(what string, match func(map[string]any) bool) map[string]any {
	c.t.Helper()
	timeout := time.After(testbudget.Wait(c.t))
	for {
		select {
		case record, ok := <-c.records:
			if !ok {
				c.t.Errorf("session ended before %s; stderr: %s", what, c.stderr)
				return nil
			}
			if match(record) {
				return record
			}
		case <-timeout:
			c.t.Errorf("timed out before %s; stderr: %s", what, c.stderr)
			return nil
		}
	}
}

// ask sends a prompt and returns the final assistant text of its run.
func (c *embedClient) ask(text string) string {
	c.t.Helper()
	c.send(map[string]any{"id": "p", "type": "prompt", "message": text})
	answer := ""
	c.until("agent_settled", func(record map[string]any) bool {
		if message, ok := record["message"].(map[string]any); ok && record["type"] == "message_end" && message["role"] == "assistant" {
			raw, _ := json.Marshal(message["content"])
			answer = embedText(raw)
		}
		return record["type"] == "agent_settled"
	})
	return answer
}

func (c *embedClient) close() error {
	c.t.Helper()
	_ = c.in.Close()
	select {
	case err := <-c.done:
		return err
	case <-time.After(testbudget.Wait(c.t)):
		return errors.New("the session did not end")
	}
}

func embedEnv(key, value string) []string {
	return []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "EMBED_KEY=" + key, "WHO=" + value}
}

func TestEmbeddedSessionsAreIsolated(t *testing.T) {
	model := newEmbedModel(t)
	agentDir := embedAgentDir(t, model.URL)
	before := strings.Join(os.Environ(), "\n")
	const sessions = 8
	var wg sync.WaitGroup
	for i := range sessions {
		cwd := t.TempDir()
		wg.Go(func() {
			key, who := fmt.Sprintf("key-%d", i), fmt.Sprintf("agent-%d", i)
			c := startEmbeddedClient(t, t.Context(), EmbeddedSession{
				Args: []string{"--model", "fake/m", "--session-dir", filepath.Join(cwd, "s"), "--session-id", who}, CWD: cwd, AgentDir: agentDir, Env: embedEnv(key, who),
			})
			for round := range 3 {
				answer := c.ask(fmt.Sprintf("run: echo $WHO $PWD %d", round))
				if want := fmt.Sprintf("%s %s %d", who, cwd, round); !strings.Contains(answer, want) {
					t.Errorf("session %d answered %q, want %q", i, answer, want)
				}
			}
			if answer := c.ask("hello " + who); answer != "echo:hello "+who {
				t.Errorf("session %d answered %q", i, answer)
			}
			if err := c.close(); err != nil {
				t.Errorf("session %d ended: %v; stderr: %s", i, err, c.stderr)
			}
		})
	}
	wg.Wait()
	model.mu.Lock()
	defer model.mu.Unlock()
	for i := range sessions {
		if got, want := model.keys[fmt.Sprintf("hello agent-%d", i)], fmt.Sprintf("Bearer key-%d", i); got != want {
			t.Errorf("session %d authenticated with %q, want %q", i, got, want)
		}
	}
	if after := strings.Join(os.Environ(), "\n"); after != before {
		t.Error("the sessions changed the process environment")
	}
}

func TestEmbeddedSessionResumesItsTranscript(t *testing.T) {
	model := newEmbedModel(t)
	agentDir, cwd := embedAgentDir(t, model.URL), t.TempDir()
	options := EmbeddedSession{Args: []string{"--model", "fake/m", "--session-dir", filepath.Join(cwd, "s"), "--session-id", "again"}, CWD: cwd, AgentDir: agentDir, Env: embedEnv("k", "w")}
	first := startEmbeddedClient(t, t.Context(), options)
	first.ask("one")
	if err := first.close(); err != nil {
		t.Fatal(err)
	}
	second := startEmbeddedClient(t, t.Context(), options)
	// system, one, its answer, count
	if answer := second.ask("count"); answer != "messages:4" {
		t.Errorf("resumed session answered %q, want messages:4", answer)
	}
	if err := second.close(); err != nil {
		t.Error(err)
	}
}

func TestEndingAnEmbeddedSessionKillsOnlyItsShells(t *testing.T) {
	model := newEmbedModel(t)
	agentDir := embedAgentDir(t, model.URL)
	start := func(who string) (*embedClient, string, context.CancelFunc) {
		cwd := t.TempDir()
		ctx, cancel := context.WithCancel(t.Context())
		c := startEmbeddedClient(t, ctx, EmbeddedSession{Args: []string{"--model", "fake/m", "--no-session"}, CWD: cwd, AgentDir: agentDir, Env: embedEnv("k", who)})
		c.send(map[string]any{"id": "p", "type": "prompt", "message": "run: echo $$ > pid; sleep 300"})
		path := filepath.Join(cwd, "pid")
		for deadline := time.Now().Add(testbudget.Wait(t)); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
				return c, strings.TrimSpace(string(data)), cancel
			}
		}
		t.Fatalf("the shell of %s did not start; stderr: %s", who, c.stderr)
		return nil, "", nil
	}
	ended, endedPID, cancel := start("ended")
	other, otherPID, stopOther := start("other")
	defer stopOther()
	alive := func(pid string) bool {
		stat, err := os.ReadFile("/proc/" + pid + "/stat")
		return err == nil && !strings.Contains(string(stat), ") Z ")
	}
	if !alive(endedPID) || !alive(otherPID) {
		t.Skip("no /proc")
	}
	cancel()
	select {
	case <-ended.done:
	case <-time.After(testbudget.Wait(t)):
		t.Fatal("the cancelled session did not end")
	}
	for deadline := time.Now().Add(testbudget.Wait(t)); alive(endedPID) && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
	}
	if alive(endedPID) {
		t.Error("the ended session's shell still runs")
	}
	// A kill reaches its process after the call that sent it returned, so the other shell is watched for a while.
	for deadline := time.Now().Add(900 * time.Millisecond); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if !alive(otherPID) {
			t.Fatal("ending one session killed another's shell")
		}
	}
	// Abort ends the other session's run and leaves the session usable.
	other.send(map[string]any{"id": "a", "type": "abort"})
	other.until("abort response", func(r map[string]any) bool { return r["id"] == "a" })
	if answer := other.ask("still here"); answer != "echo:still here" {
		t.Errorf("after abort the session answered %q", answer)
	}
}

func TestEmbeddedSessionContainsAFactoryPanic(t *testing.T) {
	model := newEmbedModel(t)
	c := startEmbeddedClient(t, t.Context(), EmbeddedSession{
		Args: []string{"--model", "fake/m", "--no-session"}, CWD: t.TempDir(), AgentDir: embedAgentDir(t, model.URL), Env: embedEnv("k", "w"),
		Extensions: []extension.InlineExtension{extension.NamedInlineExtension{Name: "bad", Factory: func(extension.API) error { panic("boom") }}},
	})
	select {
	case err := <-c.done:
		if err == nil || !strings.Contains(err.Error(), "boom") {
			t.Errorf("session ended with %v, want the panic", err)
		}
	case <-time.After(testbudget.Wait(t)):
		t.Fatal("the session did not end")
	}
}

// --offline is the session's own: its registry stays off the network and its shells see PI_OFFLINE, unlike the process.
func TestEmbeddedOfflineIsTheSessions(t *testing.T) {
	ctx, session, end := beginEmbedded(t.Context(), &EmbeddedSession{Args: []string{"--offline"}, Env: []string{"A=1"}})
	defer end(new(error))
	if value, _ := session.Lookup("PI_OFFLINE"); value != "1" {
		t.Fatalf("PI_OFFLINE = %q", value)
	}
	if codingagent.NewModelRegistryWithEnv(t.TempDir(), sessionenv.From(ctx).Overlay()).ModelNetworkEnabled() {
		t.Fatal("an offline session's registry may use the network")
	}
	if _, set := os.LookupEnv("PI_OFFLINE"); set && !codingagent.ModelNetworkEnabled() {
		t.Skip("the process itself is offline")
	}
	if !codingagent.NewModelRegistry(t.TempDir()).ModelNetworkEnabled() {
		t.Fatal("the process went offline with the session")
	}
}

// A panic of a goroutine nothing awaits goes to the embedding program, which stays up.
func TestEmbeddedUncaughtPanicReachesTheProgram(t *testing.T) {
	got := make(chan any, 1)
	defer codingagent.SetUncaughtGoroutineHandler(func(value any, _ []byte) { got <- value })()
	go func() {
		defer codingagent.RecoverUncaught()
		panic("background")
	}()
	select {
	case value := <-got:
		if value != "background" {
			t.Fatalf("value = %v", value)
		}
	case <-time.After(testbudget.Wait(t)):
		t.Fatal("the panic did not reach the program")
	}
}
