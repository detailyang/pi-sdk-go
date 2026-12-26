//go:build unix

package cli

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// TestRPCAgentSubscriberWaitsForStdoutBackpressureOnEveryEvent covers
// agent.subscribe(async () => await waitForRawStdoutBackpressure()) (rpc-mode.ts:361-363):
// the agent loop does not hand an event to the next subscriber, nor start the
// next event, until the wait returns, once per event. Subscriber A is the
// writer before it, C a subscriber after it.
func TestRPCAgentSubscriberWaitsForStdoutBackpressureOnEveryEvent(t *testing.T) {
	streamFn := func(context.Context, *ai.Model, ai.TranscriptContext, ai.StreamOptions) (*ai.AssistantMessageEventStream, error) {
		message := &ai.AssistantMessage{Content: []ai.AssistantContentBlock{ai.TextContent{Text: "done"}}, API: "test", Provider: "test", Model: "mock", StopReason: ai.StopReasonStop}
		stream := ai.NewAssistantMessageEventStream()
		_ = stream.Push(ai.StartEvent{Partial: &ai.AssistantMessage{API: "test", Provider: "test", Model: "mock", StopReason: ai.StopReasonPending}})
		_ = stream.Push(ai.DoneEvent{Reason: ai.StopReasonStop, Message: message})
		return stream, nil
	}
	a, err := agent.NewAgent(agent.AgentOptions{Model: &ai.Model{ID: "mock", DisplayName: "mock", Capabilities: ai.ModelCapabilities{ContextWindow: 8192}}, StreamFn: streamFn})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var seenByA, seenByC, waits int
	counts := func() (int, int, int) { mu.Lock(); defer mu.Unlock(); return seenByA, seenByC, waits }
	a.Subscribe(func(context.Context, agent.AgentEvent) error { mu.Lock(); seenByA++; mu.Unlock(); return nil })
	entered, release := make(chan struct{}, 1), make(chan struct{})
	first := true
	defer subscribeStdoutBackpressure(a, func() {
		mu.Lock()
		waits++
		block := first
		first = false
		mu.Unlock()
		if block {
			entered <- struct{}{}
			<-release
		}
	})()
	a.Subscribe(func(context.Context, agent.AgentEvent) error { mu.Lock(); seenByC++; mu.Unlock(); return nil })

	done := make(chan error, 1)
	go func() { done <- a.Prompt(t.Context(), "hi") }()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("the prompt finished (%v) without waiting for stdout backpressure on its first event", err)
	case <-time.After(testbudget.Wait(t)):
		t.Fatal("the backpressure wait was never entered")
	}
	if a1, c1, w1 := counts(); a1 != 1 || c1 != 0 || w1 != 1 {
		t.Fatalf("while the first wait blocks: writer saw %d events, later subscriber %d, waits %d; want 1, 0, 1", a1, c1, w1)
	}
	select {
	case err := <-done:
		t.Fatalf("the prompt finished (%v) while stdout was backpressured", err)
	default:
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	a2, c2, w2 := counts()
	if a2 < 2 || c2 != a2 || w2 != a2 {
		t.Errorf("after release: writer saw %d events, later subscriber %d, waits %d; want every event waited on once", a2, c2, w2)
	}
}
