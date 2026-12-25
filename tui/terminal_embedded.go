package tui

// pig additive (D671): Pi draws on the one terminal of its process. A program that embeds interactive sessions gives each
// a terminal of its own, whose keyboard modes, size and end belong to that session.

import (
	"io"
	"os"
	"sync"
	"sync/atomic"
)

// embeddedTerminalState is what the process terminal keeps in package variables.
type embeddedTerminalState struct {
	kitty, modifyOtherKeys, keyboardPushed atomic.Bool
}

// embeddedKittyTerminals counts the embedded terminals that confirmed the Kitty protocol. Key matching has no terminal at hand, and an
// embedding program shows all its terminals in one emulator, so the keys are read as Kitty's while any of them speaks it.
var embeddedKittyTerminals atomic.Int32

// NewEmbeddedTerminal returns the terminal of one embedded session on tty, the program's side of a pseudo-terminal. onWriteError gets
// the first failed write; the writes after it are dropped.
func NewEmbeddedTerminal(tty *os.File, onWriteError func(error)) *ProcessTerminal {
	t := newProcessTerminal(tty, tty, &embeddedOutput{out: tty, onError: onWriteError})
	t.embedded = &embeddedTerminalState{}
	return t
}

// embeddedOutput keeps a failed write from the process-wide write-error handler.
type embeddedOutput struct {
	out     io.Writer
	failed  atomic.Bool
	once    sync.Once
	onError func(error)
}

func (o *embeddedOutput) Write(data []byte) (int, error) {
	if o.failed.Load() {
		return len(data), nil
	}
	if _, err := o.out.Write(data); err != nil {
		o.failed.Store(true)
		if o.onError != nil {
			o.once.Do(func() { o.onError(err) })
		}
	}
	return len(data), nil
}

func (t *ProcessTerminal) setKittyActive(active bool) {
	if t.embedded == nil {
		SetKittyProtocolActive(active)
		return
	}
	if t.embedded.kitty.Swap(active) == active {
		return
	}
	if active {
		embeddedKittyTerminals.Add(1)
	} else {
		embeddedKittyTerminals.Add(-1)
	}
}

func (t *ProcessTerminal) modifyOtherKeys() *atomic.Bool {
	if t.embedded == nil {
		return &modifyOtherKeysActive
	}
	return &t.embedded.modifyOtherKeys
}

func (t *ProcessTerminal) keyboardPushed() *atomic.Bool {
	if t.embedded == nil {
		return &keyboardProtocolPushed
	}
	return &t.embedded.keyboardPushed
}

// terminalEnvironment is the environment an embedding program describes its terminals with; nil is the process's.
var terminalEnvironment atomic.Pointer[map[string]string]

// SetTerminalEnvironment makes env, instead of the process environment, describe the terminals sessions draw on (TERM, COLORTERM,
// TERM_PROGRAM and the like): the process of an embedding program was started from some other terminal, or from none.
func SetTerminalEnvironment(env map[string]string) {
	terminalEnvironment.Store(&env)
	ResetCapabilitiesCache()
}

// Getenv is os.Getenv for the variables that describe the terminal.
func Getenv(name string) string {
	value, _ := lookupEnv(name)
	return value
}

func lookupEnv(name string) (string, bool) {
	if env := terminalEnvironment.Load(); env != nil {
		value, ok := (*env)[name]
		return value, ok
	}
	return os.LookupEnv(name)
}
