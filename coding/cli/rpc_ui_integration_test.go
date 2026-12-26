package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding/rpcclient"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// lockedBuffer collects a child's stderr, which reaches it through exec's copy goroutine: that goroutine runs on its own schedule, so a test that saw an event on another stream must waitFor a line the child wrote before the event, not read String() at once.
type lockedBuffer struct {
	mu    sync.Mutex
	b     bytes.Buffer
	grown chan struct{} // closed by the next Write once a waitFor is parked on it
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.grown != nil {
		close(b.grown)
		b.grown = nil
	}
	return b.b.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// waitFor returns the content and true once it contains want, woken by each Write. It returns the content so far and false when abort closes (the content is then final if abort is the end of the child) or d passes first.
func (b *lockedBuffer) waitFor(want string, abort <-chan struct{}, d time.Duration) (string, bool) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		b.mu.Lock()
		got := b.b.String()
		if strings.Contains(got, want) {
			b.mu.Unlock()
			return got, true
		}
		if b.grown == nil {
			b.grown = make(chan struct{})
		}
		grown := b.grown
		b.mu.Unlock()
		select {
		case <-grown:
		case <-abort:
			got = b.String()
			return got, strings.Contains(got, want)
		case <-timer.C:
			return b.String(), false
		}
	}
}

type rpcRecord = map[string]any

// rpcProcess drives one `pig --mode rpc` child over its JSONL stdin/stdout.
// Every wait synchronizes on the awaited stdout record; testbudget.Wait only
// bounds how long a hang takes to fail.
type rpcProcess struct {
	t          *testing.T
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	stderr     *lockedBuffer
	records    chan rpcRecord
	stopOutput chan struct{}
	outputDone chan struct{}
	outputMu   sync.Mutex
	outputErr  error // guarded by outputMu: the output goroutine sets it while tests poll
	budget     time.Duration
	exited     bool
}

// startRPCCommandAt runs binary with argv, a command line that starts RPC mode, and serves its protocol streams.
func startRPCCommandAt(t *testing.T, cwd string, env []string, binary string, argv ...string) *rpcProcess {
	t.Helper()
	testenv.RequireSubprocess(t, "rpc")
	cmd := exec.Command(binary, argv...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), env...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	p := newRPCClient(t, stdin, stdout)
	p.cmd = cmd
	cmd.Stderr = p.stderr
	// A descendant that outlives pig and holds the stderr copy open must not hold cleanup and waitForExit: on Windows Kill ends only pig, and Wait would otherwise wait for that descendant with no bound.
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.cleanup(stdout))
	return p
}

// newRPCClient is the client of one RPC stream pair: a child process's stdin and stdout, or a --listen connection. It starts reading records at once.
func newRPCClient(t *testing.T, in io.WriteCloser, out io.Reader) *rpcProcess {
	t.Helper()
	p := &rpcProcess{
		t: t, stdin: in, stderr: &lockedBuffer{},
		records: make(chan rpcRecord, 64),
		budget:  testbudget.Wait(t),
	}
	p.scanOutput(out)
	return p
}

// cleanup stops the output scanner and the child. A running child is killed before the stdout pipe is closed. On Windows a
// pipe read is a blocking ReadFile, and Close cancels it with CancelIoEx. A cancel that lands before the scanner has issued
// its next ReadFile finds nothing to cancel, so that read then blocks until the child writes or exits, and Close waits for
// the reader. With the child dead the pipe reaches EOF, so the scanner always returns.
func (p *rpcProcess) cleanup(stdout io.Closer) func() {
	return func() {
		close(p.stopOutput)
		if !p.exited {
			_ = p.stdin.Close()
			_ = p.cmd.Process.Kill()
		}
		_ = stdout.Close()
		<-p.outputDone
		if !p.exited {
			_ = p.cmd.Wait()
		}
	}
}

func (p *rpcProcess) setOutputErr(err error) {
	p.outputMu.Lock()
	defer p.outputMu.Unlock()
	p.outputErr = err
}

func (p *rpcProcess) outputError() error {
	p.outputMu.Lock()
	defer p.outputMu.Unlock()
	return p.outputErr
}

func (p *rpcProcess) scanOutput(stdout io.Reader) {
	p.stopOutput = make(chan struct{})
	p.outputDone = make(chan struct{})
	go func() {
		defer close(p.outputDone)
		defer close(p.records)
		readErr := rpcclient.ReadJSONLLines(stdout, func(line []byte) bool {
			var value rpcRecord
			if err := json.Unmarshal(line, &value); err != nil {
				p.setOutputErr(err)
				return false
			}
			select {
			case p.records <- value:
				return true
			case <-p.stopOutput:
				return false
			}
		})
		if p.outputError() == nil {
			p.setOutputErr(readErr)
		}
	}()
}

func (p *rpcProcess) send(line string) {
	p.t.Helper()
	if _, err := io.WriteString(p.stdin, line+"\n"); err != nil {
		p.t.Fatal(err)
	}
}

func (p *rpcProcess) sendJSON(value any) {
	p.t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		p.t.Fatal(err)
	}
	p.send(string(encoded))
}

// await consumes records until done reports true.
func (p *rpcProcess) await(what string, done func(rpcRecord) bool) {
	p.t.Helper()
	p.awaitProgress(func() string { return what }, done)
}

// awaitProgress is await with a description evaluated at failure time, so a
// timeout reports which of several awaited records arrived.
func (p *rpcProcess) awaitProgress(what func() string, done func(rpcRecord) bool) {
	p.t.Helper()
	timer := time.NewTimer(p.budget)
	defer timer.Stop()
	for {
		select {
		case record, ok := <-p.records:
			if !ok {
				p.t.Fatalf("RPC output ended before %s: %v\n%s", what(), p.outputError(), p.stderr.String())
			}
			if done(record) {
				return
			}
		case <-timer.C:
			p.t.Fatalf("RPC %s timed out after %s\n%s", what(), p.budget, p.stderr.String())
		}
	}
}

// closeInput sends EOF to the RPC process.
func (p *rpcProcess) closeInput() {
	p.t.Helper()
	if err := p.stdin.Close(); err != nil {
		p.t.Fatal(err)
	}
}

// waitForExit requires a clean exit after stdin closes. A process that never
// exits is killed and fails the test once the wait budget expires.
func (p *rpcProcess) waitForExit(what string) {
	p.t.Helper()
	waited := make(chan error, 1)
	go func() { waited <- p.cmd.Wait() }()
	timer := time.NewTimer(p.budget)
	defer timer.Stop()
	select {
	case err := <-waited:
		p.exited = true
		if err != nil {
			p.t.Fatalf("RPC process: %v\n%s", err, p.stderr.String())
		}
	case <-timer.C:
		_ = p.cmd.Process.Kill()
		<-waited
		p.exited = true
		p.t.Fatalf("RPC process did not stop after EOF %s within %s\n%s", what, p.budget, p.stderr.String())
	}
}

// closeAndWait sends EOF and requires a clean exit.
func (p *rpcProcess) closeAndWait(what string) {
	p.t.Helper()
	p.closeInput()
	p.waitForExit(what)
}

func isSuccessResponse(record rpcRecord, id string) bool {
	return record["type"] == "response" && record["id"] == id && record["success"] == true
}

func isUISelect(record rpcRecord, title string) bool {
	return record["type"] == "extension_ui_request" && record["method"] == "select" && record["title"] == title
}
