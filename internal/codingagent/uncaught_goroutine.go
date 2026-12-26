package codingagent

// uncaught_goroutine.go gives a goroutine that no caller awaits the fate Pi gives an unawaited promise that rejects: the
// process's uncaughtException handler runs, which restores the terminal, prints the error, records the crash and exits 1.
// Go has no such handler. A panic in a goroutine that does not recover ends the process with the Go runtime's stderr dump
// and no crash record.
//
// pig additive (D102).

import (
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/Pi-in-Go/PiG/chord"
	"github.com/Pi-in-Go/PiG/internal/crash"
)

var uncaughtGoroutineHandler atomic.Pointer[func(value any, stack []byte)]

// SetUncaughtGoroutineHandler installs the handler that RecoverUncaught calls and returns a function that removes it.
func SetUncaughtGoroutineHandler(handler func(value any, stack []byte)) (restore func()) {
	uncaughtGoroutineHandler.Store(&handler)
	previous := chord.SetUncaughtErrorReporter(func(err error) {
		if crash.Report(err, debug.Stack()) { // pig additive (D671): only that session ends
			return
		}
		//portlint:allow golifetime the handler ends the process, as the rethrow of an unhandled failure reaches uncaughtException; nothing outlives it
		go func() {
			defer crash.Recover()
			handler(err, nil)
		}()
	})
	return func() {
		uncaughtGoroutineHandler.CompareAndSwap(&handler, nil)
		chord.SetUncaughtErrorReporter(previous)
	}
}

// RecoverUncaught is deferred first in a goroutine that nothing awaits. Without a handler it panics again, so the Go
// runtime reports the original panic as it does for an unguarded goroutine.
func RecoverUncaught() {
	if value := recover(); value != nil {
		reportUncaught(value, debug.Stack())
	}
}

func reportUncaught(value any, stack []byte) {
	if crash.Report(value, stack) { // pig additive (D671): only that session ends
		return
	}
	handler := uncaughtGoroutineHandler.Load()
	if handler == nil {
		panic(value)
	}
	(*handler)(value, stack)
}

// backgroundGroup joins goroutines the interactive session starts. A panic in one reaches the uncaught handler.
type backgroundGroup struct {
	sync.WaitGroup
	// recoverUncaught, when set, takes a panic in place of RecoverUncaught (pig additive (D671)).
	recoverUncaught func()
}

// Go runs task in a new goroutine that the group's Wait joins.
func (g *backgroundGroup) Go(task func()) {
	g.WaitGroup.Go(func() {
		defer crash.Recover()

		if g.recoverUncaught != nil {
			defer g.recoverUncaught()
		} else {
			defer RecoverUncaught()
		}
		task()
	})
}
