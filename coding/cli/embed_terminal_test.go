// SPDX-License-Identifier: MIT

//go:build linux

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

type embedScreen struct {
	t       *testing.T
	ptmx    *os.File
	tty     *os.File
	resized chan struct{}
	out     *embedLog
	stderr  *embedLog
	done    chan error
	cancel  context.CancelFunc
}

func startEmbeddedTerminal(t *testing.T, options EmbeddedSession) *embedScreen {
	t.Helper()
	SetupEmbedding(EmbedProcess{})
	ptmx, tty := openPTY(t, 30, 100)
	ctx, cancel := context.WithCancel(t.Context())
	s := &embedScreen{t: t, ptmx: ptmx, tty: tty, resized: make(chan struct{}, 1), out: &embedLog{}, stderr: &embedLog{}, done: make(chan error, 1), cancel: cancel}
	options.TTY, options.Resized, options.Stderr = tty, s.resized, s.stderr
	go func() { _, _ = ptmx.WriteTo(s.out) }()
	go func() {
		err := RunEmbeddedTerminal(ctx, options)
		_ = tty.Close()
		s.done <- err
	}()
	t.Cleanup(func() { cancel(); _ = s.wait(); _ = ptmx.Close() })
	return s
}

func (s *embedScreen) wait() error {
	select {
	case err := <-s.done:
		s.done <- err
		return err
	case <-time.After(testbudget.Wait(s.t)):
		return errors.New("the session did not end")
	}
}

var embedEscapes = regexp.MustCompile(`\x1b(\[[0-9;?<>=]*[a-zA-Z]|\][^\x07\x1b]*(\x07|\x1b\\)|_[^\x07\x1b]*(\x07|\x1b\\))`)

func (s *embedScreen) text() string { return embedEscapes.ReplaceAllString(s.out.String(), "") }

func (s *embedScreen) see(want string) {
	s.t.Helper()
	for deadline := time.Now().Add(testbudget.Wait(s.t)); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if strings.Contains(s.text(), want) {
			return
		}
		select {
		case err := <-s.done:
			s.done <- err
			s.t.Fatalf("the session ended before %q: %v; stderr: %s", want, err, s.stderr)
		default:
		}
	}
	text := s.text()
	s.t.Fatalf("the terminal never showed %q; it ends with %q; stderr: %s", want, text[max(0, len(text)-1500):], s.stderr)
}

func (s *embedScreen) enter(text string) {
	s.t.Helper()
	if _, err := s.ptmx.WriteString(text); err != nil {
		s.t.Error(err)
	}
	time.Sleep(50 * time.Millisecond)
	_, _ = s.ptmx.WriteString("\r")
}

func embedReady(ready chan struct{}) extension.InlineExtension {
	return extension.NamedInlineExtension{Name: "ready", Factory: func(pi extension.API) error {
		pi.OnSessionStart(func(context.Context, extension.SessionStartEvent) error { close(ready); return nil })
		return nil
	}}
}

func TestEmbeddedTerminalsAreIsolated(t *testing.T) {
	model := newEmbedModel(t)
	agentDir := embedAgentDir(t, model.URL)
	before := strings.Join(os.Environ(), "\n")
	var wg sync.WaitGroup
	for i := range 4 {
		cwd := t.TempDir()
		wg.Go(func() {
			who, ready := fmt.Sprintf("term-%d", i), make(chan struct{})
			s := startEmbeddedTerminal(t, EmbeddedSession{
				Args: []string{"--model", "fake/m", "--session-dir", filepath.Join(cwd, "s"), "--session-id", who}, CWD: cwd, AgentDir: agentDir,
				Env: embedEnv("k"+who, who), Extensions: []extension.InlineExtension{embedReady(ready)},
			})
			select {
			case <-ready:
			case err := <-s.done:
				t.Errorf("ended early: %v; stderr: %s", err, s.stderr)
				return
			}
			s.enter("run: echo =$WHO=")
			s.see("=" + who + "=")
			_ = unix.IoctlSetWinsize(int(s.ptmx.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Col: 70, Row: 20})
			s.resized <- struct{}{}
			s.enter("hello")
			s.see("echo:hello")
			s.enter("/quit")
			if err := s.wait(); err != nil {
				t.Errorf("%s ended: %v; stderr: %s", who, err, s.stderr)
			}
			for other := range 4 {
				if other != i && strings.Contains(s.text(), fmt.Sprintf("term-%d", other)) {
					t.Errorf("%s shows another session's output", who)
				}
			}
		})
	}
	wg.Wait()
	if after := strings.Join(os.Environ(), "\n"); after != before {
		t.Error("the sessions changed the process environment")
	}
}

// Cancelling a session, or losing its terminal, ends it and the shell it runs, and no other session.
func TestEndingAnEmbeddedTerminal(t *testing.T) {
	for _, how := range []string{"cancel", "hangup"} {
		t.Run(how, func(t *testing.T) {
			model := newEmbedModel(t)
			agentDir := embedAgentDir(t, model.URL)
			start := func() (*embedScreen, string) {
				cwd, ready := t.TempDir(), make(chan struct{})
				s := startEmbeddedTerminal(t, EmbeddedSession{Args: []string{"--model", "fake/m", "--no-session"}, CWD: cwd, AgentDir: agentDir, Env: embedEnv("k", "w"), Extensions: []extension.InlineExtension{embedReady(ready)}})
				select {
				case <-ready:
				case err := <-s.done:
					t.Fatalf("ended early: %v; stderr: %s", err, s.stderr)
				}
				s.enter("run: echo $$ > pid; sleep 300")
				for deadline := time.Now().Add(testbudget.Wait(t)); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
					if data, err := os.ReadFile(filepath.Join(cwd, "pid")); err == nil && len(data) > 0 {
						return s, strings.TrimSpace(string(data))
					}
				}
				t.Fatalf("no shell; screen: %q", s.text())
				return nil, ""
			}
			ended, endedPID := start()
			_, otherPID := start()
			alive := func(pid string) bool {
				stat, err := os.ReadFile("/proc/" + pid + "/stat")
				return err == nil && !strings.Contains(string(stat), ") Z ")
			}
			if !alive(endedPID) {
				t.Skip("no /proc")
			}
			if how == "cancel" {
				ended.cancel()
			} else {
				_ = ended.ptmx.Close()
			}
			if err := ended.wait(); err != nil {
				t.Errorf("ended with %v; stderr: %s", err, ended.stderr)
			}
			for deadline := time.Now().Add(testbudget.Wait(t)); alive(endedPID) && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			}
			if alive(endedPID) {
				t.Error("the ended session's shell still runs")
			}
			for deadline := time.Now().Add(900 * time.Millisecond); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
				if !alive(otherPID) {
					t.Fatal("ending one session killed another's shell")
				}
			}
		})
	}
}
