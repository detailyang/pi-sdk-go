//go:build linux

package cli

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// waitReplaceLog polls the fixture log until it holds at least n lines.
func waitReplaceLog(t *testing.T, path string, n int, what string) []string {
	t.Helper()
	deadline := time.Now().Add(testbudget.Wait(t))
	for {
		if data, err := os.ReadFile(path); err == nil && len(strings.Fields(string(data))) > 0 {
			if lines := strings.Split(strings.TrimSpace(string(data)), "\n"); len(lines) >= n {
				return replaceLogLines(t, path)
			}
		}
		if time.Now().After(deadline) {
			data, _ := os.ReadFile(path)
			t.Fatalf("interactive mode never logged %s (%d lines wanted); log:\n%s", what, n, data)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Pi's interactive mode runs /new, /resume, /clone and /fork through runtimeHost, so each builds the replacement Session and its extensions through the Session factory and rebinds once (setRebindSession). The extension processes are fresh instances: A to E below.
// interactivePig is one interactive pig process on a pseudo-terminal, started with the session-replace fixture.
type interactivePig struct {
	t      *testing.T
	master *os.File
	exited chan struct{}
	output *ptyOutput
	log    string
	// home is PIG_HOME and dir the startup working directory.
	home, dir string
	// cmd is the pig process, for a test that signals it.
	cmd *exec.Cmd
}

// interactivePigOptions shapes one interactive pig process: args are the model flags it starts with, env extends the environment, and prepare runs on the home (PIG_HOME) before the process starts, for a test that seeds the agent directory.
type interactivePigOptions struct {
	args    []string
	env     []string
	prepare func(home string)
}

func (p *interactivePig) send(text string) {
	p.t.Helper()
	if _, err := p.master.WriteString(text); err != nil {
		p.t.Fatal(err)
	}
}

// command types a slash command and submits it once its autocomplete settled.
func (p *interactivePig) command(text string) {
	p.t.Helper()
	p.send(text)
	time.Sleep(200 * time.Millisecond)
	p.send("\r")
}

func (p *interactivePig) quit() {
	p.t.Helper()
	// A fork prefills the editor with the selected message once the replacement returned, a moment after its last extension event.
	time.Sleep(700 * time.Millisecond)
	p.command("\x15/quit")
	select {
	case <-p.exited:
	case <-time.After(testbudget.Wait(p.t)):
		p.t.Fatalf("/quit did not exit; screen tail: %q", tail(p.output.since(0), 1500))
	}
}

func tail(data []byte, n int) []byte {
	return data[max(0, len(data)-n):]
}
