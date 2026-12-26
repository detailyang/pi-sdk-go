package cli

import (
	"bytes"
	"io"
	"os/exec"
	"testing"
	"time"

	json "github.com/Pi-in-Go/PiG/extensions/sdk/json"
)

// rpcStringID is a string request id in its wire form.
func rpcStringID(value string) rpcRequestID {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return encoded
}

// rawRPCProcess reads RPC stdout lines as bytes, so tests compare the serialized wire form rather than a decoded value.
type rawRPCProcess struct {
	t      *testing.T
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stderr bytes.Buffer
	lines  chan string
	budget time.Duration
}

func (p *rawRPCProcess) send(line string) {
	p.t.Helper()
	if _, err := io.WriteString(p.stdin, line+"\n"); err != nil {
		p.t.Fatal(err)
	}
}

func (p *rawRPCProcess) line() string {
	p.t.Helper()
	select {
	case line, ok := <-p.lines:
		if !ok {
			p.t.Fatalf("RPC output ended\n%s", p.stderr.String())
		}
		return line
	case <-time.After(p.budget):
		p.t.Fatalf("RPC output timed out after %s\n%s", p.budget, p.stderr.String())
		return ""
	}
}

func (p *rawRPCProcess) close() {
	p.t.Helper()
	_ = p.stdin.Close()
	for line := range p.lines {
		p.t.Errorf("unexpected RPC output after the awaited records: %s", line)
	}
	if err := p.cmd.Wait(); err != nil {
		p.t.Errorf("RPC process: %v\n%s", err, p.stderr.String())
	}
}
