package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/coding/pigversion"
)

// Pi gives an extension `ctx.signal` as runner.getSignalFn() (runner.ts:917-920), bound to `() => this.agent.signal` (agent-session.ts:3368): the signal of the run in progress (agent.ts:336-338), undefined while no run is active.
// Every handler of a run, a command issued during it and a tool's context see that one object, and aborting the run aborts it while a handler that holds it is still in flight. The run's signal is cleared before agent_settled.
// testdata/ctx-signal.mjs records ctx.signal at each entry point; a signal is named by the order it first appears in.
type ctxSignalRow struct {
	Where   string `json:"where"`
	Signal  string `json:"signal"`
	Aborted *bool  `json:"aborted,omitempty"`
	// Outcome and ParamAborted are set by the rows a handler writes after it waited on the signal.
	Outcome      string `json:"outcome,omitempty"`
	ParamAborted *bool  `json:"paramAborted,omitempty"`
	// SameAsCtx is whether the tool's signal parameter is ctx.signal itself.
	SameAsCtx *bool `json:"sameAsCtx,omitempty"`
}

// ctxSignalPollReport is where testdata/ctx-signal-poll.mjs, a second extension that reads ctx.signal from a timer, records the changes it sees.
func ctxSignalPollReport(report string) string { return report + ".poll" }

// startCtxSignalPi starts the pinned Pi in RPC mode with the same fixture and Pi's test-faux provider.
func startCtxSignalPi(t *testing.T, extraEnv ...string) (*rpcProcess, string) {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	piRoot := filepath.Join(root, "extensions", "sdk-ts", "node_modules", "@earendil-works", "pi-coding-agent")
	metadata, err := os.ReadFile(filepath.Join(piRoot, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct{ Version string }
	if err := json.Unmarshal(metadata, &pkg); err != nil || pkg.Version != pigversion.UpstreamPackageVersion {
		t.Fatalf("Pi version = %q, %v", pkg.Version, err)
	}
	home := t.TempDir()
	report := filepath.Join(t.TempDir(), "report.jsonl")
	env := append([]string{"HOME=" + home, "PI_CODING_AGENT_DIR=" + filepath.Join(home, "agent"), "CTX_SIGNAL_REPORT=" + report, "CTX_SIGNAL_POLL_REPORT=" + ctxSignalPollReport(report)}, extraEnv...)
	args := []string{filepath.Join(piRoot, "dist", "cli.js"), "--mode", "rpc", "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-session", "--model", "test-faux/faux-1",
		"-e", filepath.Join(root, "test", "parity", "testdata", "test-faux-provider.ts"), "-e", filepath.Join(root, "coding", "cli", "testdata", "ctx-signal.mjs"), "-e", filepath.Join(root, "coding", "cli", "testdata", "ctx-signal-poll.mjs")}
	return startJSONLProcessAt(t, t.TempDir(), env, "node", args...), report
}

func readCtxSignalReport(t *testing.T, report string) []ctxSignalRow {
	t.Helper()
	data, err := os.ReadFile(report)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var rows []ctxSignalRow
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var row ctxSignalRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	return rows
}

// awaitCtxSignalRow polls the report until a row for where exists.
func awaitCtxSignalRow(t *testing.T, p *rpcProcess, report, where string) {
	t.Helper()
	deadline := time.Now().Add(p.budget)
	for time.Now().Before(deadline) {
		for _, row := range readCtxSignalReport(t, report) {
			if row.Where == where {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %s row in the report:%s\n%s", where, formatCtxSignalRows(readCtxSignalReport(t, report)), p.stderr.String())
}

var ctxSignalNone = ctxSignalRow{Signal: "undefined"}

// awaitCtxSignalPollRow waits until the timer extension has recorded the given state.
func awaitCtxSignalPollRow(t *testing.T, p *rpcProcess, report, signal string) {
	t.Helper()
	deadline := time.Now().Add(p.budget)
	for time.Now().Before(deadline) {
		for _, row := range readCtxSignalReport(t, ctxSignalPollReport(report)) {
			if row.Signal == signal {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the timer extension never recorded ctx.signal %s\n%s", signal, p.stderr.String())
}

func ctxSignalPollWant(signal string) ctxSignalRow {
	return ctxSignalRow{Where: "poll", Signal: signal}
}

// awaitCtxSignalPoll waits until the timer extension has recorded every row of want, then requires it recorded nothing else: its states follow the run with no request in between.
func awaitCtxSignalPoll(t *testing.T, p *rpcProcess, report string, want []ctxSignalRow) {
	t.Helper()
	deadline := time.Now().Add(p.budget)
	for len(readCtxSignalReport(t, ctxSignalPollReport(report))) < len(want) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	// A late extra transition would show here.
	time.Sleep(100 * time.Millisecond)
	if got := readCtxSignalReport(t, ctxSignalPollReport(report)); !reflect.DeepEqual(got, want) {
		t.Fatalf("ctx.signal read by a timer:\n got %s\nwant %s\n%s", formatCtxSignalRows(got), formatCtxSignalRows(want), p.stderr.String())
	}
}

func ctxSignalWant(where string, rest ctxSignalRow) ctxSignalRow {
	rest.Where = where
	return rest
}

func formatCtxSignalRows(rows []ctxSignalRow) string {
	var b strings.Builder
	for _, row := range rows {
		encoded, _ := json.Marshal(row)
		b.WriteString("\n  " + string(encoded))
	}
	return b.String()
}
