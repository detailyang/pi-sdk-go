package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// The upstream suite uses live Anthropic. This fixture preserves its model,
// prompts, RPC process and persistence path, replacing only the remote server.
// Small replies use keepRecentTokens=1 so manual compaction has a compactable prefix.
type upstreamRPC struct {
	p           *rpcProcess
	seen        []rpcRecord
	next        int
	agentDir    string
	mu          sync.Mutex
	requests    []json.RawMessage
	release     chan struct{}
	releaseOnce sync.Once
	started     chan struct{}
	startedOnce sync.Once
}

func (f *upstreamRPC) waitForProviderRequest() {
	f.p.t.Helper()
	select {
	case <-f.started:
	case <-time.After(f.p.budget):
		f.p.t.Fatal("provider request did not start")
	}
}

func (f *upstreamRPC) unblock() { f.releaseOnce.Do(func() { close(f.release) }) }
func (f *upstreamRPC) await(what string, done func(rpcRecord) bool) {
	f.p.t.Helper()
	f.p.await(what, func(r rpcRecord) bool { f.seen = append(f.seen, r); return done(r) })
}
func (f *upstreamRPC) response(id string) rpcRecord {
	f.p.t.Helper()
	var response rpcRecord
	f.await(id, func(r rpcRecord) bool {
		if r["type"] == "response" && r["id"] == id {
			response = r
			return true
		}
		return false
	})
	return response
}
func (f *upstreamRPC) command(typ string, fields rpcRecord) rpcRecord {
	f.p.t.Helper()
	f.next++
	id := fmt.Sprintf("request-%d", f.next)
	if fields == nil {
		fields = rpcRecord{}
	}
	fields["type"] = typ
	fields["id"] = id
	f.p.sendJSON(fields)
	r := f.response(id)
	if r["success"] != true {
		f.p.t.Fatalf("%s: %#v", typ, r)
	}
	data, _ := r["data"].(map[string]any)
	return data
}
func (f *upstreamRPC) prompt(text string) []rpcRecord {
	f.p.t.Helper()
	start := len(f.seen)
	f.command("prompt", rpcRecord{"message": text})
	f.await("settled", func(r rpcRecord) bool { return r["type"] == "agent_settled" })
	return f.seen[start:]
}
func (f *upstreamRPC) finish() {
	f.p.t.Helper()
	f.p.closeInput()
	timer := time.NewTimer(f.p.budget)
	defer timer.Stop()
	for {
		select {
		case r, ok := <-f.p.records:
			if !ok {
				if err := f.p.outputError(); err != nil {
					f.p.t.Fatal(err)
				}
				f.p.waitForExit("after draining all responses")
				return
			}
			f.seen = append(f.seen, r)
		case <-timer.C:
			f.p.t.Fatal("RPC output did not close")
		}
	}
}
func (f *upstreamRPC) diskEntries() []rpcRecord {
	f.p.t.Helper()
	var files []string
	err := filepath.WalkDir(filepath.Join(f.agentDir, "sessions"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".jsonl") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		f.p.t.Fatal(err)
	}
	if len(files) != 1 {
		f.p.t.Fatalf("session files=%v", files)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		f.p.t.Fatal(err)
	}
	var entries []rpcRecord
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		var entry rpcRecord
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			f.p.t.Fatal(err)
		}
		entries = append(entries, entry)
	}
	return entries
}
func rpcEntryIDs(entries []any) []any {
	ids := make([]any, len(entries))
	for i, e := range entries {
		ids[i] = e.(map[string]any)["id"]
	}
	return ids
}
func assertRPCDefined(t *testing.T, v any) {
	t.Helper()
	if v == nil {
		t.Fatal("expected defined value")
	}
}
