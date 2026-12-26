package codingagent

// pig additive (D671): Pi's interactive mode owns its process: the standard streams, the signals and the exit. A program that
// embeds interactive sessions gives each a terminal and keeps the process to itself.

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/Pi-in-Go/PiG/internal/codingagent/tools"
	"github.com/Pi-in-Go/PiG/internal/crash"
	"github.com/Pi-in-Go/PiG/internal/sessionenv"
	"github.com/Pi-in-Go/PiG/tui"
)

// InteractiveEmbedding is what an embedding program provides in place of the process.
type InteractiveEmbedding struct {
	// TTY is the program's side of the session's pseudo-terminal.
	TTY *os.File
	// Resized receives when the terminal's size changed, as SIGWINCH tells a process.
	Resized <-chan struct{}
	// Stderr takes what the mode reports outside the terminal's screen.
	Stderr io.Writer

	terminal *tui.ProcessTerminal
}

// embed gives the mode a terminal of its own on the embedding's TTY.
func (m *InteractiveMode) embed() {
	if e := m.opts.Embedding; e != nil {
		e.terminal = tui.NewEmbeddedTerminal(e.TTY, m.embeddedTerminalGone)
		m.opts.Terminal = e.terminal
		m.copyClipboard = func(text string) error {
			copier := hostClipboardCopier()
			copier.stdout = terminalOutput{e.terminal}
			copier.ordered = func(write func()) { m.writeBetweenFrames(func() { m.writeOutsideStop(write) }) }
			copier.getenv = m.getenv
			return copier.copy(text)
		}
	}
}

func (m *InteractiveMode) stdin() *os.File {
	if e := m.opts.Embedding; e != nil {
		return e.TTY
	}
	return os.Stdin
}

func (m *InteractiveMode) stdout() *os.File {
	if e := m.opts.Embedding; e != nil {
		return e.TTY
	}
	return os.Stdout
}

func (m *InteractiveMode) stderr() io.Writer {
	if e := m.opts.Embedding; e != nil {
		return e.Stderr
	}
	return os.Stderr
}

// writeStdout is a direct write to the terminal, where no renderer takes part.
func (m *InteractiveMode) writeStdout(data string) {
	if e := m.opts.Embedding; e != nil {
		e.terminal.Write(data)
		return
	}
	tui.WriteToTerminal(os.Stdout, data)
}

func (m *InteractiveMode) enterRawMode() (restore func(), drain func() error, err error) {
	if e := m.opts.Embedding; e != nil {
		return e.terminal.EnterRawModeWithDrain()
	}
	return tui.EnterRawModeWithDrain()
}

// killDetachedChildren kills the shells of this mode: all of the process's, or those of the embedded session.
func (m *InteractiveMode) killDetachedChildren() {
	if m.opts.Embedding == nil {
		tools.KillTrackedDetachedChildren()
		return
	}
	if m.runCtx != nil {
		tools.KillSessionDetachedChildren(sessionenv.From(m.runCtx))
	}
}

// embeddedTerminalGone ends an embedded session whose terminal went away, as the hangup of its terminal ends Pi's process.
// It returns at once: a caller may hold the terminal's output lock or be the owner loop.
func (m *InteractiveMode) embeddedTerminalGone(error) {
	go func() { //portlint:allow golifetime runs once per session and only asks the loop to end; its caller may hold the terminal's output lock or be the loop
		defer m.recoverUncaught()
		m.killDetachedChildren()
		m.ShutdownFromSignal()
	}()
}

// endOnCrash makes a panic on any goroutine of the session end the mode. It does not wait: the panicking goroutine may hold a lock the report needs.
func (m *InteractiveMode) endOnCrash() {
	crash.Current().OnCrash(func(e *crash.Error) {
		go func() { //portlint:allow golifetime runs once per session and only asks the loop to end; its caller may hold the terminal's output lock or be the loop
			defer crash.Recover()
			m.embeddedCrash(e.Value, e.Stack)
		}()
	})
}

// embeddedCrash ends an embedded session for a panic outside its owner loop: Run returns ErrInteractiveCrashed.
func (m *InteractiveMode) embeddedCrash(value any, stack []byte) {
	m.crashOnce.Do(func() {
		m.uncaughtCrash(value, stack, m.stderr())
		m.fatalRuntime.Store(true)
		m.requestShutdown()
	})
}

// recoverUncaught is RecoverUncaught for a goroutine of this mode.
func (m *InteractiveMode) recoverUncaught() {
	value := recover()
	if value == nil {
		return
	}
	stack := debug.Stack()
	if m.opts.Embedding != nil {
		m.embeddedCrash(value, stack)
		crash.Report(value, stack)
		return
	}
	reportUncaught(value, stack)
}

func (m *InteractiveMode) printStdout(format string, args ...any) {
	if e := m.opts.Embedding; e != nil {
		e.terminal.Write(fmt.Sprintf(format, args...))
		return
	}
	_, _ = fmt.Printf(format, args...)
}

// terminalOutput writes through a terminal, in turn with the writes of its renderer.
type terminalOutput struct{ terminal *tui.ProcessTerminal }

func (o terminalOutput) Write(data []byte) (int, error) {
	o.terminal.Write(string(data))
	return len(data), nil
}

// getenv reads the environment of the session the mode runs.
func (m *InteractiveMode) getenv(name string) string {
	if m.runCtx == nil {
		return os.Getenv(name)
	}
	value, _ := sessionenv.From(m.runCtx).Lookup(name)
	return value
}

func (m *InteractiveMode) editorTerminal() editorTerminal {
	e := m.opts.Embedding
	if e == nil {
		return editorTerminal{stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr, getenv: os.Getenv}
	}
	return editorTerminal{
		stdin: e.TTY, stdout: e.TTY, stderr: e.TTY, getenv: m.getenv,
		dir: m.opts.CWD, env: sessionenv.From(m.runCtx).Environ(),
	}
}
