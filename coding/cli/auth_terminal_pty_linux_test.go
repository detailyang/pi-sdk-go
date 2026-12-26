//go:build linux

package cli

// pi: packages/coding-agent/src/cli/auth-terminal.ts (readSecret and the process terminal, on a pseudo-terminal)

import (
	"bytes"
	"os"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

const secretPrompt = "Secret: "

// syncBuffer is an output writer the test reads while readSecret's goroutine may still write.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func termiosOf(t *testing.T, tty *os.File) unix.Termios {
	t.Helper()
	termios, err := unix.IoctlGetTermios(int(tty.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatalf("read terminal modes: %v", err)
	}
	return *termios
}

// waitForRawMode returns once readSecret has put the terminal in raw mode: it writes its prompt first, so the prompt is no proof.
func waitForRawMode(t *testing.T, tty *os.File) unix.Termios {
	t.Helper()
	deadline := time.Now().Add(testbudget.Wait(t))
	for {
		termios := termiosOf(t, tty)
		if termios.Lflag&(unix.ECHO|unix.ICANON) == 0 {
			return termios
		}
		if time.Now().After(deadline) {
			t.Fatal("terminal never entered raw mode")
		}
		time.Sleep(time.Millisecond)
	}
}

type secretResult struct {
	value string
	err   error
}

func awaitSecret(t *testing.T, done <-chan secretResult) secretResult {
	t.Helper()
	select {
	case got := <-done:
		return got
	case <-time.After(testbudget.Wait(t)):
		t.Fatal("readSecret did not return")
		return secretResult{}
	}
}

func writeMaster(t *testing.T, master *os.File, data string) {
	t.Helper()
	if _, err := master.WriteString(data); err != nil {
		t.Fatalf("type into the terminal: %v", err)
	}
}
