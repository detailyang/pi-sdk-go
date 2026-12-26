package cli

import (
	"slices"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// Pi starts shutdown() for stdin's end in an event-loop iteration after the line, so the microtasks of earlier commands and of a published agent_end finish first (rpc-mode.ts:355-360,726-742,802-805). Stdin end therefore settles before it starts the shutdown, and a settle that reports the mode ended abandons the shutdown.
func TestRPCShutdownInputEndSettlesBeforeShutdownStarts(t *testing.T) {
	build := func(order *[]string, settle func() bool) *rpcShutdown {
		step := func(name string) func() { return func() { *order = append(*order, name) } }
		s := newRPCShutdown(step("detach"), step("dispose"), step("flush"), func(int) { *order = append(*order, "exit") })
		s.settle = settle
		return s
	}
	var order []string
	build(&order, func() bool { order = append(order, "settle"); return true }).inputEnd()
	if want := []string{"settle", "detach", "dispose", "flush", "exit"}; !slices.Equal(order, want) {
		t.Fatalf("stdin end ran %v, want %v", order, want)
	}
	order = nil
	build(&order, func() bool { order = append(order, "settle"); return false }).inputEnd()
	if want := []string{"settle"}; !slices.Equal(order, want) {
		t.Fatalf("an abandoned settle ran %v, want %v", order, want)
	}
}

func TestRPCShutdownWaitsForTheFirstBindBeforeDispose(t *testing.T) {
	bound := make(chan struct{})
	detached := make(chan struct{})
	disposed := make(chan struct{})
	s := newRPCShutdown(func() { close(detached) }, func() { close(disposed) }, func() {}, func(int) {})
	s.bound = bound
	done := make(chan struct{})
	go func() { s.requested(); close(done) }()
	select {
	case <-detached:
		t.Fatal("the shutdown detached before the first bind ended")
	case <-time.After(100 * time.Millisecond):
	}
	close(bound)
	for _, step := range []chan struct{}{detached, disposed, done} {
		select {
		case <-step:
		case <-time.After(testbudget.Wait(t)):
			t.Fatal("the shutdown did not run after the first bind ended")
		}
	}
}
