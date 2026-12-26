// SPDX-License-Identifier: MIT

package crash

import (
	"context"
	"errors"
	"iter"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

func crashOf(t *testing.T, s *Scope) *Error {
	t.Helper()
	select {
	case <-s.Crashed():
		return s.Err()
	case <-time.After(testbudget.Wait(t)):
		t.Fatal("the scope did not crash")
		return nil
	}
}

// Whatever starts the goroutine, its panic ends the scope it was started in and no other.
func TestAPanicEndsItsScope(t *testing.T) {
	boom := func() { panic("boom") }
	ways := map[string]func(){
		"goroutine": func() { go func() { defer Recover(); boom() }() },
		"nested": func() {
			go func() { defer Recover(); go func() { defer Recover(); boom() }() }()
		},
		"wait group": func() { var g sync.WaitGroup; g.Go(Guard(boom)); g.Wait() },
		"timer":      func() { AfterFunc(time.Millisecond, boom) },
		"timer of a timer": func() {
			AfterFunc(time.Millisecond, func() { AfterFunc(time.Millisecond, boom) })
		},
		"context callback": func() {
			ctx, cancel := context.WithCancel(context.Background())
			ContextAfterFunc(ctx, boom)
			cancel()
		},
		"coroutine": func() {
			go func() {
				defer Recover()
				next, stop := iter.Pull(func(func(int) bool) { boom() })
				defer stop()
				next()
			}()
		},
		"dial of net/http": func() {
			client := &http.Client{Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
				defer Recover()
				boom()
				return nil, nil
			}}, Timeout: time.Second}
			go func() {
				defer Recover()
				if response, err := client.Get("http://crash.invalid/"); err == nil {
					_ = response.Body.Close()
				}
			}()
		},
	}
	for name, start := range ways {
		t.Run(name, func(t *testing.T) {
			other := NewScope(nil)
			s := NewScope(nil)
			defer other.End()
			defer s.End()
			other.Do(func() {
				s.Do(start)
				if Current() != other {
					t.Error("Do left the goroutine in the inner scope")
				}
			})
			if e := crashOf(t, s); e.Value != "boom" || !strings.Contains(e.Error(), "boom (crash.TestAPanicEndsItsScope") {
				t.Errorf("error = %v", e)
			}
			if other.Err() != nil {
				t.Errorf("another scope crashed: %v", other.Err())
			}
		})
	}
}

func TestAPanicOutsideScopesGoesToTheHandler(t *testing.T) {
	got := make(chan *Error, 2)
	previous := SetHandler(func(e *Error) { got <- e })
	defer func() { SetHandler(previous) }()
	go func() { defer Recover(); panic("free") }()
	s := NewScope(nil)
	release := make(chan struct{})
	s.Do(func() {
		go func() { defer Recover(); <-release; panic("late") }()
	})
	s.End()
	if e := <-got; e.Value != "free" {
		t.Errorf("handler got %v", e)
	}
	close(release)
	if e := <-got; e.Value != "late" {
		t.Errorf("handler got %v", e)
	}
	if s.Err() != nil {
		t.Error("an ended scope crashed")
	}
}

// The goroutines of a pooled connection carry the scope that dialed it.
func TestACallbackCrashesTheScopeThatMadeIt(t *testing.T) {
	dialer, user := NewScope(nil), NewScope(nil)
	defer dialer.End()
	defer user.End()
	var callback func()
	user.Do(func() {
		scope := Current()
		callback = func() { defer scope.Recover(); panic("boom") }
	})
	dialer.Do(func() { go callback() })
	_ = crashOf(t, user)
	if dialer.Err() != nil {
		t.Error("the scope of the goroutine crashed")
	}
}

func TestAHandlerThatPanicsIsContained(t *testing.T) {
	s := NewScope(func(*Error) { panic("handler") })
	defer s.End()
	s.Do(func() { go func() { defer Recover(); panic("boom") }() })
	if e := crashOf(t, s); e.Value != "boom" {
		t.Errorf("error = %v", e)
	}
}

func TestAnEndedScopeWritesNothing(t *testing.T) {
	s := NewScope(nil)
	ended := 0
	s.Do(func() {
		OnEnd(func() { ended++ })
		OnEnd(func() { t.Error("a withdrawn end ran") })()
		OnEnd(func() { panic("cleanup") })
		if err := Write(func() error { return nil }); err != nil {
			t.Error(err)
		}
	})
	s.End()
	s.Do(func() {
		if err := Write(func() error { t.Error("written"); return nil }); err == nil {
			t.Error("Write succeeded after End")
		}
	})
	if s.Do(func() { OnEnd(func() { ended++ }) }); ended != 2 {
		t.Errorf("OnEnd ran %d times", ended)
	}
}

func TestCallKeepsTheCause(t *testing.T) {
	previous := SetHandler(func(*Error) {})
	defer func() { SetHandler(previous) }()
	cause := errors.New("cause")
	if err := Call(func() error { panic(cause) }); !errors.Is(err, cause) {
		t.Errorf("err = %v", err)
	}
	var m map[string]int
	if err := Call(func() error { m["a"] = 1; return nil }); err == nil || !strings.Contains(err.Error(), "TestCallKeepsTheCause") {
		t.Errorf("err = %v, want where it happened", err)
	}
	if err := Call(func() error { panic(nil) }); err == nil {
		t.Error("panic(nil) was lost")
	} else if _, ok := errors.AsType[*runtime.PanicNilError](err); !ok {
		t.Errorf("err = %v", err)
	}
}

// A program runs sessions for months: what is kept of an ended one must go once its goroutines have.
func TestAnEndedScopeIsForgotten(t *testing.T) {
	count := func() (n int) { scopes.Range(func(any, any) bool { n++; return true }); return n }
	for range 100 {
		s := NewScope(nil)
		s.Do(func() {})
		s.End()
	}
	for deadline := time.Now().Add(testbudget.Wait(t)); count() > 10; runtime.GC() {
		if time.Now().After(deadline) {
			t.Fatalf("%d scopes are left", count())
		}
	}
}

// `pig` embeds nothing: there an unguarded panic ends the process with the runtime's report, as before.
func TestWithoutAnEmbeddingAPanicEndsTheProcess(t *testing.T) {
	if os.Getenv("CRASH_CHILD") != "" {
		go func() { defer Recover(); panic("plain") }()
		time.Sleep(testbudget.Wait(t))
		return
	}
	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
	child.Env = append(os.Environ(), "CRASH_CHILD=1")
	out, err := child.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "panic: plain") || strings.Contains(string(out), "[recovered") {
		t.Errorf("err = %v, output:\n%s", err, out)
	}
}
