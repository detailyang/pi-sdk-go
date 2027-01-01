// SPDX-License-Identifier: MIT

package oppi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

type harness struct {
	t   *testing.T
	ctx context.Context
	cwd string
	s   *session
}

func newHarness(t *testing.T, options Options) *harness {
	t.Helper()
	if options.BashTimeout == 0 {
		options.BashTimeout = defaultTimeout
	}
	if options.MaxOutputBytes == 0 {
		options.MaxOutputBytes = defaultOutputBytes
	}
	options.OutputDir = filepath.Join(t.TempDir(), "out")
	cwd := t.TempDir()
	s := &session{Options: options, settings: func() extension.Settings { return nil }}
	s.cwd.Store(&cwd)
	return &harness{t: t, cwd: cwd, s: s, ctx: extension.WithContext(t.Context(), extension.NewContext(cwd, nil, func() error { return nil }, extension.ContextActions{}))}
}

// call prepares and executes as the agent does.
func (h *harness) call(define func() (extension.ToolDefinition, error), args map[string]any) (string, extension.AgentToolResult) {
	h.t.Helper()
	definition, err := define()
	if err != nil {
		h.t.Fatal(err)
	}
	raw, _ := json.Marshal(args)
	if raw, err = definition.PrepareArguments(raw); err != nil {
		return err.Error(), extension.AgentToolResult{IsError: true}
	}
	result, err := definition.Execute(h.ctx, "id", raw, nil)
	if err != nil {
		return err.Error(), extension.AgentToolResult{IsError: true}
	}
	return result.Content[0].(ai.TextContent).Text, result
}

func (h *harness) outputs() []string {
	files, _ := filepath.Glob(filepath.Join(h.s.OutputDir, "*"))
	return files
}

func needsBash(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the commands need a Unix shell")
	}
}

func TestBashReportsOutputAndExitCode(t *testing.T) {
	needsBash(t)
	h := newHarness(t, Options{})
	for _, c := range []struct {
		command, want string
		failed        bool
	}{
		{"echo one; echo two >&2", "one\ntwo", false},
		{"true", "(no output)", false},
		{"echo no; exit 3", "no\n[exit code 3]", true},
		{`printf '10%%\r50%%\r100%%\n'`, "100%", false},
		// Opening /dev/stderr again truncates a file, but what follows must not land behind a hole.
		{"echo early; echo mid > /dev/stderr; echo late", "mid\nlate", false},
	} {
		got, result := h.call(h.s.bash, map[string]any{"cmd": c.command})
		if got != c.want || result.IsError != c.failed {
			t.Errorf("%s: got %q (error %v), want %q (error %v)", c.command, got, result.IsError, c.want, c.failed)
		}
	}
	if files := h.outputs(); len(files) != 0 {
		t.Errorf("short outputs left files: %v", files)
	}
}

func TestBashCutsTheMiddleOfLongOutput(t *testing.T) {
	needsBash(t)
	h := newHarness(t, Options{MaxOutputBytes: 300})
	got, result := h.call(h.s.bash, map[string]any{"command": "seq 1 1000"})
	files := h.outputs()
	if len(files) != 1 {
		t.Fatalf("output files: %v, want one", files)
	}
	if full, _ := os.ReadFile(files[0]); strings.Count(string(full), "\n") != 1000 {
		t.Errorf("the full output has %d lines, want 1000", strings.Count(string(full), "\n"))
	}
	var head, tail, first, last int
	before, after, _ := strings.Cut(got, "[... ")
	_, numbers, _ := strings.Cut(after, "(lines ")
	_, _ = fmt.Sscanf(numbers, "%d-%d of 1000)", &first, &last)
	lines := strings.Split(strings.TrimSpace(before), "\n")
	_, _ = fmt.Sscan(lines[len(lines)-1], &head)
	_, rest, _ := strings.Cut(after, "...]\n")
	_, _ = fmt.Sscan(rest, &tail)
	if !strings.HasPrefix(got, "1\n2\n") || !strings.HasSuffix(got, "\n1000") || head == 0 || first != head+1 || last != tail-1 {
		t.Errorf("head ends at %d, lines %d-%d omitted, tail starts at %d:\n%s", head, first, last, tail, got)
	}
	if !strings.Contains(got, files[0]) {
		t.Errorf("the result does not name %s", files[0])
	}
	var structured struct {
		Output    string `json:"output"`
		Truncated bool   `json:"truncated"`
	}
	if err := json.Unmarshal(result.StructuredContent, &structured); err != nil || structured.Truncated || strings.Count(structured.Output, "\n") != 1000 {
		t.Errorf("a script got truncated=%v and %d lines (%v)", structured.Truncated, strings.Count(structured.Output, "\n"), err)
	}
}

func TestClipAgreesWithTheFileForAnyWindow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	var all strings.Builder
	for i := range 2000 {
		fmt.Fprintf(&all, "line %d é\n", i+1)
	}
	if err := os.WriteFile(path, []byte(all.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	want := ""
	for _, window := range []int64{1 << 20, 2000} { // the whole file, and only its ends
		c, err := readCapture(file, int64(all.Len()), window)
		if err != nil {
			t.Fatal(err)
		}
		got, clipped := c.clip(900, path)
		if !clipped || strings.Contains(got, "\uFFFD") {
			t.Errorf("window %d: clipped %v: %s", window, clipped, got)
		}
		if want == "" {
			want = got
		}
		if got != want {
			t.Errorf("window %d gives\n%s\nwant\n%s", window, got, want)
		}
	}
	long := strings.Repeat("é", 5000)
	if got, _ := (capture{head: long, tail: long, whole: true, bytes: int64(len(long)), lines: 1}).clip(100, path); !strings.Contains(got, "(lines 1-1 of 1)") || strings.Contains(got, "\uFFFD") {
		t.Errorf("one long line: %s", got)
	}
}

func TestBashTimeoutStopsOnlyTheForeground(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux tells a background job from the foreground")
	}
	h := newHarness(t, Options{})
	beat, foreground := filepath.Join(h.cwd, "beat"), filepath.Join(h.cwd, "foreground")
	// The job writes to the output of the call, which would block it or end it on a pipe. The foreground command handles SIGINT, so only SIGKILL ends it.
	command := fmt.Sprintf(`(while :; do echo beat; echo x >> %s; sleep 0.05; done) &
echo $! > job
bash -c 'trap : INT; echo $$ > %s; while :; do sleep 0.1; done'`, beat, foreground)
	started := time.Now()
	got, result := h.call(h.s.bash, map[string]any{"command": command, "timeout": "0.5"})
	job := strings.TrimSpace(read(t, filepath.Join(h.cwd, "job")))
	t.Cleanup(func() {
		if pid, err := strconv.Atoi(job); err == nil {
			if process, err := os.FindProcess(pid); err == nil {
				_ = process.Kill()
			}
		}
	})
	if !result.IsError || !strings.Contains(got, "[timed out after 0.5s") {
		t.Errorf("result: %s", got)
	}
	if elapsed := time.Since(started); elapsed > testbudget.Wait(t) {
		t.Errorf("the call took %s", elapsed)
	}
	if _, err := os.Stat("/proc/" + strings.TrimSpace(read(t, foreground))); err == nil {
		t.Error("the foreground command still runs")
	}
	size := len(read(t, beat))
	for deadline := time.Now().Add(testbudget.Wait(t)); len(read(t, beat)) < size+10; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the background job stopped")
		}
	}
}

func TestBashDoesNotWaitForBackgroundJobs(t *testing.T) {
	needsBash(t)
	h := newHarness(t, Options{})
	got, _ := h.call(h.s.bash, map[string]any{"command": "sleep 300 & echo $!"})
	h.call(h.s.bash, map[string]any{"command": "kill " + got})
	if strings.TrimSpace(got) == "" || strings.Contains(got, "timed out") {
		t.Errorf("got %q", got)
	}
}

func TestBashAbortKillsTheGroup(t *testing.T) {
	needsBash(t)
	h := newHarness(t, Options{})
	ctx, cancel := context.WithCancel(h.ctx)
	h.ctx = ctx
	go func() {
		for {
			if _, err := os.Stat(filepath.Join(h.cwd, "started")); err == nil || t.Context().Err() != nil {
				cancel()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	if got, result := h.call(h.s.bash, map[string]any{"command": "echo partial; touch started; sleep 300"}); got != "partial\n[command aborted]" || !result.IsError {
		t.Errorf("got %q", got)
	}
}

func TestBashRejectsBadArguments(t *testing.T) {
	h := newHarness(t, Options{})
	if got, _ := h.call(h.s.bash, map[string]any{"comand": "ls"}); got != `bash: missing required argument "command". Unknown argument "comand". bash takes: command (string, required), timeout (seconds, optional).` {
		t.Errorf("got %q", got)
	}
	if got, _ := h.call(h.s.bash, map[string]any{"command": "ls", "timeout": 0}); !strings.Contains(got, "Invalid timeout 0") {
		t.Errorf("got %q", got)
	}
}

func TestFileToolsAcceptOtherNamesAndSayWhatTheyDid(t *testing.T) {
	h := newHarness(t, Options{})
	path := filepath.Join(h.cwd, "a.txt")
	if got, _ := h.call(h.s.write, map[string]any{"file_path": "a.txt", "contents": "one\ntwo\nthree\n"}); got != "Wrote a.txt (3 lines, 14 bytes)." {
		t.Errorf("write: %q", got)
	}
	if got, _ := h.call(h.s.read, map[string]any{"filename": "a.txt", "start_line": 2, "lines": 1}); !strings.HasPrefix(got, "two") {
		t.Errorf("read: %q", got)
	}
	for _, c := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"file_path": "a.txt", "old_string": "two", "new_string": "2"}, "one\n2\nthree\n"},
		{map[string]any{"path": "a.txt", "edits": []any{map[string]any{"old_str": "one", "new_str": "1"}, map[string]any{"old": "three", "new": "3"}}}, "1\n2\n3\n"},
		{map[string]any{"path": "a.txt", "edits": map[string]any{"old": "2", "new": "zwei"}}, "1\nzwei\n3\n"},
	} {
		got, result := h.call(h.s.edit, c.args)
		if content := read(t, path); content != c.want {
			t.Errorf("edit %v left %q, want %q", c.args, content, c.want)
		}
		if result.IsError || !strings.HasPrefix(got, "Edited a.txt (") || !strings.Contains(got, "+") || !strings.Contains(got, "-") {
			t.Errorf("edit: %q", got)
		}
	}
	if got, result := h.call(h.s.edit, map[string]any{"path": "a.txt", "old": "absent", "new": "x"}); !result.IsError || strings.Contains(got, "Edited") {
		t.Errorf("a failed edit answered %q", got)
	}
	if got, _ := h.call(h.s.write, map[string]any{"path": "b"}); !strings.Contains(got, `missing required argument "content"`) {
		t.Errorf("write: %q", got)
	}
}

// The reservation of a call is released by the tool and by the session.
func TestParallelWritesKeepCallOrder(t *testing.T) {
	h := newHarness(t, Options{})
	definition, err := h.s.write()
	if err != nil {
		t.Fatal(err)
	}
	params := json.RawMessage(`{"path":"a","content":"x"}`)
	first, second := definition.ReserveCallOrder(params), definition.ReserveCallOrder(params)
	var order []string
	var wg sync.WaitGroup
	wg.Go(func() { second.Wait(); order = append(order, "second"); second.Release() })
	time.Sleep(20 * time.Millisecond)
	order = append(order, "first")
	first.Release()
	first.Release()
	wg.Wait()
	if strings.Join(order, " ") != "first second" {
		t.Errorf("order: %v", order)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
