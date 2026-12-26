// SPDX-License-Identifier: MIT

// Package crash keeps a panic on any goroutine of an embedded session from
// ending the program.
//
// Go ends the process for a panic that its goroutine does not recover. For Pi,
// which runs one session per process, that is an uncaught exception and right.
// A program that embeds many sessions must lose one session at most. So every
// goroutine, timer and cleanup of this module starts guarded:
//
//	go func() {
//		defer crash.Recover()
//		...
//	}()
//
// A guarded panic goes to the [Scope] of its goroutine, which ends that
// session, or to the program's handler when it belongs to none. With neither,
// as in `pig`, Recover does not recover and the runtime ends the process.
//
// A goroutine inherits its scope from the one that starts it, through the
// goroutine labels of runtime/pprof. They reach goroutines the standard
// library starts too, such as the dials of net/http. Timers and context
// callbacks inherit nothing, so [AfterFunc] and [ContextAfterFunc] hand the
// scope over.
//
// pig additive (D671): Pi has no in-process embedding.
package crash

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

// Error is a recovered panic.
type Error struct {
	Value any
	Stack []byte
}

func (e *Error) Error() string {
	if at := e.origin(); at != "" {
		return fmt.Sprintf("panic: %v (%s)", e.Value, at)
	}
	return fmt.Sprintf("panic: %v", e.Value)
}

// origin is the function and line that panicked: the first frame below the last call of panic.
func (e *Error) origin() string {
	lines := strings.Split(string(e.Stack), "\n")
	at := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "panic(") {
			at = i
		}
	}
	if at < 0 {
		return ""
	}
	for i := at + 2; i+1 < len(lines); i += 2 {
		name := lines[i]
		if strings.HasPrefix(name, "runtime.") || strings.HasPrefix(name, "iter.") { // a nil dereference; a coroutine that hands its panic on
			continue
		}
		if end := strings.LastIndexByte(name, '('); end > 0 {
			name = name[:end]
		}
		file, _, _ := strings.Cut(strings.TrimSpace(lines[i+1]), " ")
		return path.Base(name) + " " + filepath.Base(file)
	}
	return ""
}

// Unwrap is the panic's value when that is an error.
func (e *Error) Unwrap() error {
	err, _ := e.Value.(error)
	return err
}

// Scope is what a panic may end: one embedded session.
type Scope struct {
	labels  context.Context // carries the goroutine label of the scope
	key     unsafe.Pointer  // the label set, as the runtime holds it
	crashed chan struct{}
	onCrash func(*Error)

	mu     sync.Mutex
	err    *Error
	onEnd  map[uint64]func()
	nextID uint64

	writes sync.RWMutex // held for reading by Write
	closed bool
}

var (
	scopes  sync.Map // address of a label set, as uintptr -> *Scope
	lastID  atomic.Uint64
	handler atomic.Pointer[func(*Error)]
)

// SetHandler installs what takes a panic that belongs to no scope, and returns the previous one. Nil removes it.
func SetHandler(fn func(*Error)) (previous func(*Error)) {
	var next *func(*Error)
	if fn != nil {
		next = &fn
	}
	if old := handler.Swap(next); old != nil {
		return *old
	}
	return nil
}

// NewScope returns a scope that calls onCrash for its first panic, on the goroutine that panicked and after Crashed is closed. That goroutine may
// hold a lock of the session, so nothing may wait for onCrash without a bound.
func NewScope(onCrash func(*Error)) *Scope {
	s := &Scope{crashed: make(chan struct{}), onCrash: onCrash}
	//portlint:allow ctxbackground the context only carries the label map; nothing waits on it
	s.labels = pprof.WithLabels(context.Background(), pprof.Labels("pig_session", strconv.FormatUint(lastID.Add(1), 10)))
	return s
}

// Do runs fn, and what it starts, in the scope.
func (s *Scope) Do(fn func()) {
	previous := goroutineLabels()
	defer setGoroutineLabels(previous)
	s.enter()
	fn()
}

// enter puts the calling goroutine into the scope. A nil scope changes nothing.
func (s *Scope) enter() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.key == nil {
		pprof.SetGoroutineLabels(s.labels)
		s.key = goroutineLabels()
		id := uintptr(s.key)
		scopes.Store(id, s)
		// The runtime cannot reuse the address while a goroutine carries the labels.
		runtime.AddCleanup((*byte)(s.key), func(id uintptr) { scopes.Delete(id) }, id)
		return
	}
	setGoroutineLabels(s.key)
}

// OnCrash adds fn to what a panic calls. It runs before what was there.
func (s *Scope) OnCrash(fn func(*Error)) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.onCrash
	s.onCrash = func(e *Error) {
		if next != nil {
			defer next(e)
		}
		fn(e)
	}
}

// OnEnd registers fn to run when the scope of the calling goroutine ends, for what a session that never cleaned up leaves behind: its child
// processes. The returned call removes it. In a scope that has ended it runs at once. Without a scope it does nothing.
func OnEnd(fn func()) (remove func()) {
	s := Current()
	if s == nil {
		return func() {}
	}
	if s.hasEnded() {
		Guard(fn)()
		return func() {}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.onEnd == nil {
		s.onEnd = map[uint64]func(){}
	}
	s.nextID++
	id := s.nextID
	s.onEnd[id] = fn
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.onEnd, id)
	}
}

// Crashed is closed after the first panic.
func (s *Scope) Crashed() <-chan struct{} { return s.crashed }

// Err is the first panic, or nil.
func (s *Scope) Err() *Error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// End ends the scope: the program no longer waits for its goroutines. What they do afterwards must not reach the session's files, which
// another run of the session may own by then, so Write refuses. A later panic goes to the program's handler.
func (s *Scope) End() {
	s.writes.Lock()
	s.closed = true
	s.writes.Unlock()
	s.mu.Lock()
	s.onCrash = nil
	onEnd := s.onEnd
	s.onEnd = nil
	if s.key != nil {
		// A goroutine that was given up on may carry the labels for as long as the program runs; it needs no more than this of the scope.
		scopes.Store(uintptr(s.key), ended)
	}
	s.mu.Unlock()
	for _, fn := range onEnd {
		s.Do(Guard(fn))
	}
}

// ended stands for every scope that has ended.
var ended = &Scope{closed: true}

func (s *Scope) hasEnded() bool {
	s.writes.RLock()
	defer s.writes.RUnlock()
	return s.closed
}

func (s *Scope) crash(e *Error) {
	s.mu.Lock()
	first := s.err == nil
	if first {
		s.err = e
	}
	onCrash := s.onCrash
	s.mu.Unlock()
	if !first {
		return
	}
	close(s.crashed)
	if onCrash != nil {
		onCrash(e)
	}
}

// Current is the scope of the calling goroutine, or nil.
func Current() *Scope {
	key := goroutineLabels()
	if key == nil {
		return nil
	}
	s, _ := scopes.Load(uintptr(key))
	scope, _ := s.(*Scope)
	return scope
}

// Recover, deferred first in a goroutine, keeps its panic from ending an embedding program.
func Recover() {
	scope, orphan := Current(), handler.Load()
	if scope == nil && orphan == nil {
		return // the panic goes on
	}
	value := recover()
	if value == nil && fault.Load() != nil {
		pc, _, _, _ := runtime.Caller(1)
		value = provoke(pc)
	}
	if value != nil {
		report(scope, orphan, value, debug.Stack())
	}
}

// Recover is the function Recover for a callback that runs on a goroutine of another scope: a pooled connection's goroutines carry the scope that dialed
// it, not the one whose request it serves. Take the scope with Current where the callback is made. A nil scope is the program.
func (s *Scope) Recover() {
	orphan := handler.Load()
	if s == nil && orphan == nil {
		return
	}
	value := recover()
	if value == nil && fault.Load() != nil {
		pc, _, _, _ := runtime.Caller(1)
		value = provoke(pc)
	}
	if value != nil {
		report(s, orphan, value, debug.Stack())
	}
}

// recoverIn is Recover for the wrapper of fn, a function value.
func recoverIn(fn any) {
	scope, orphan := Current(), handler.Load()
	if scope == nil && orphan == nil {
		return
	}
	value := recover()
	if value == nil && fault.Load() != nil {
		value = provoke(reflect.ValueOf(fn).Pointer())
	}
	if value != nil {
		report(scope, orphan, value, debug.Stack())
	}
}

// fault is a test's choice of the guarded goroutines that panic.
var fault atomic.Pointer[func(site string) bool]

// SetFault makes the guarded goroutines that pick accepts panic as they end, until the returned call. pick gets the function that the guard is in,
// such as "coding.(*Session).start.func1", on the goroutine itself. It is for tests.
func SetFault(pick func(site string) bool) (restore func()) {
	if !testing.Testing() {
		panic("crash: SetFault outside a test")
	}
	fault.Store(&pick)
	return func() { fault.CompareAndSwap(&pick, nil) }
}

func provoke(pc uintptr) (value any) {
	pick := fault.Load()
	if pick == nil {
		return nil
	}
	site := path.Base(runtime.FuncForPC(pc).Name())
	defer func() { value = recover() }()
	if (*pick)(site) {
		panic("injected into " + site)
	}
	return nil
}

// Report takes a panic that its caller recovered. It is false when nothing takes it, and the caller should panic again.
func Report(value any, stack []byte) bool {
	scope, fallback := Current(), handler.Load()
	if scope == nil && fallback == nil {
		return false
	}
	report(scope, fallback, value, stack)
	return true
}

func report(scope *Scope, orphan *func(*Error), value any, stack []byte) {
	e, ok := value.(*Error)
	if !ok {
		e = &Error{Value: value, Stack: stack}
	}
	// A handler that panics must not undo the guard.
	defer func() { _ = recover() }() // pig additive (D671): the panic that is being reported is the one that counts.
	if scope != nil && !scope.hasEnded() {
		scope.crash(e)
		return
	}
	if orphan != nil {
		(*orphan)(e)
	}
}

// Guard returns fn with its panic recovered.
func Guard(fn func()) func() {
	return func() {
		defer recoverIn(fn)
		fn()
	}
}

// Cleanup is Guard for runtime.AddCleanup, whose functions run on a goroutine of the runtime.
func Cleanup[T any](fn func(T)) func(T) {
	return func(arg T) {
		defer recoverIn(fn)
		fn(arg)
	}
}

// Catch, deferred, turns a panic into the function's error where Recover would recover it. It is for a callback that the standard library calls on
// a goroutine of its own, and for work that others wait for.
func Catch(err *error) {
	if Current() == nil && handler.Load() == nil {
		return
	}
	if value := recover(); value != nil {
		*err = &Error{Value: value, Stack: debug.Stack()}
	}
}

// Call is fn with Catch.
func Call(fn func() error) (err error) {
	defer Catch(&err)
	return fn()
}

// AfterFunc is time.AfterFunc with fn guarded, in the caller's scope.
func AfterFunc(d time.Duration, fn func()) *time.Timer { return time.AfterFunc(d, inScope(fn)) }

// ContextAfterFunc is context.AfterFunc with fn guarded, in the caller's scope.
func ContextAfterFunc(ctx context.Context, fn func()) (stop func() bool) {
	return context.AfterFunc(ctx, inScope(fn))
}

// inScope guards fn for a goroutine that inherits no scope.
func inScope(fn func()) func() {
	labels := goroutineLabels()
	return func() {
		setGoroutineLabels(labels)
		defer recoverIn(fn)
		fn()
	}
}

// Write runs fn, a write to a file of the session, unless the scope of the calling goroutine has ended.
func Write(fn func() error) error {
	s := Current()
	if s == nil {
		return fn()
	}
	s.writes.RLock()
	defer s.writes.RUnlock()
	if s.closed {
		return errEnded
	}
	return fn()
}

type endedError struct{}

func (endedError) Error() string { return "the session has ended" }

var errEnded error = endedError{}

// The runtime keeps these for packages outside the standard library (go.dev/issue/67401). The public API sets a label but cannot read one back.

//go:linkname goroutineLabels runtime/pprof.runtime_getProfLabel
func goroutineLabels() unsafe.Pointer

//go:linkname setGoroutineLabels runtime/pprof.runtime_setProfLabel
func setGoroutineLabels(labels unsafe.Pointer)
