//go:build !race && unix

package cli

import (
	"context"
	"io"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
)

// pipelineFaux returns a faux provider that streams 16-byte deltas (TokenSize 4) with the two responses of one run queued: the write tool call of deltas deltas, then the closing text.
func pipelineFaux(deltas int) *ai.FauxProviderHandle {
	size := 4
	faux := ai.NewFauxProvider(ai.FauxConfig{TokenSize: &ai.FauxTokenSize{Min: &size, Max: &size}, Models: []ai.FauxModelDefinition{{ID: "faux-1", ContextWindow: 10_000_000, MaxTokens: 1_000_000}}})
	skeleton := len(ai.SafeJsonStringify(map[string]any{"path": "out.txt", "content": ""}))
	arguments := map[string]any{"path": "out.txt", "content": strings.Repeat("x", deltas*16-skeleton)}
	faux.SetResponses([]ai.FauxResponseStep{
		ai.FauxAssistantMessage(ai.FauxToolCall("write", arguments, &ai.FauxToolCallOptions{ID: "call_pipeline"}), ai.FauxAssistantMessageOptions{StopReason: string(ai.StopReasonToolUse)}),
		ai.FauxAssistantMessage(ai.FauxContentString("done"), ai.FauxAssistantMessageOptions{}),
	})
	return faux
}

func pipelineServices(b *testing.B) *coding.AgentSessionServices {
	b.Setenv("PIG_HOME", b.TempDir())
	services, err := coding.CreateAgentSessionServices(coding.CreateAgentSessionServicesOptions{CWD: b.TempDir(), AgentDir: b.TempDir()})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(services.Close)
	return services
}

func runRPCPipeline(b *testing.B, deltas int, meter *pipelineMeter) {
	services := pipelineServices(b)
	faux := pipelineFaux(deltas)
	session, err := coding.NewSession(services, coding.SessionOptions{Model: faux.GetModel(), NoSession: true, ResourceLoader: coding.NoResources, SystemPrompt: "Test"})
	if err != nil {
		b.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := newStdoutQueue(io.Discard, func(err error) { b.Error(err) })
	defer out.Close()
	write := func(v any) { writeJSONLine(out, v) }
	// responses is runRPCMode's response turn, which forward hands to the loop chain (rpcLoopChain.observeCommands).
	h := &rpcHost{
		ctx: ctx, cancel: cancel,
		writeRPC:        write,
		responses:       &rpcResponseTurn{write: write},
		requestShutdown: func() {},
		conversionErr:   make(chan error, 1),
		stdoutWait:      func(ctx context.Context) { out.Wait(ctx) },
	}
	h.forward(session)
	runtime.GC()
	meter.begin(b)
	b.StartTimer()
	_, err = session.Send(ctx, "write the file")
	if err == nil {
		err = session.FlushEvents(ctx)
	}
	out.Wait(ctx)
	b.StopTimer()
	meter.end(b)
	if err != nil {
		b.Fatal(err)
	}
	for _, unsubscribe := range h.unsubscribeEvents {
		unsubscribe()
	}
	if err := session.Close(); err != nil {
		b.Fatal(err)
	}
	h.forwarders.Wait()
	if calls := faux.CallCount(); calls != 2 {
		b.Fatalf("provider calls = %d, want the tool call and the closing text", calls)
	}
}

// pipelineMeter accumulates wall time, process CPU (getrusage RUSAGE_SELF: wall time hides the CPU that goroutine hand-offs burn on other threads), allocations and bytes over the measured runs only.
type pipelineMeter struct {
	wall, cpu      time.Duration
	allocs, bytes  uint64
	before         runtime.MemStats
	start          time.Time
	startCPU       time.Duration
	deltas, rounds int
}

func processCPU(tb testing.TB) time.Duration {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		tb.Fatal(err)
	}
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}

func (m *pipelineMeter) begin(tb testing.TB) {
	runtime.ReadMemStats(&m.before)
	m.startCPU = processCPU(tb)
	m.start = time.Now()
}

func (m *pipelineMeter) end(tb testing.TB) {
	m.wall += time.Since(m.start)
	m.cpu += processCPU(tb) - m.startCPU
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	m.allocs += after.Mallocs - m.before.Mallocs
	m.bytes += after.TotalAlloc - m.before.TotalAlloc
	m.rounds++
}

func (m *pipelineMeter) report(b *testing.B) {
	total := float64(m.deltas * m.rounds)
	b.ReportMetric(float64(m.wall.Nanoseconds())/total, "ns/delta")
	b.ReportMetric(float64(m.cpu.Nanoseconds())/total, "cpu-ns/delta")
	b.ReportMetric(float64(m.bytes)/total, "B/delta")
	b.ReportMetric(float64(m.allocs)/total, "allocs/delta")
}
