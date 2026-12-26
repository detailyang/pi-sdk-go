package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// The provider bridge is the transport a process with no extension runtime uses to reach PiG's provider implementations (pi-ai builtin APIs, D74): pi-subagents' detached runner,
// forked workers. Each case drives the real stream through an OpenAI-compatible server.
func bridgeServer(t *testing.T, hold chan struct{}) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"DO\"}}]}\n\n")
		flusher.Flush()
		if hold != nil {
			select {
			case <-hold:
			case <-r.Context().Done():
				return
			}
		}
		_, _ = fmt.Fprint(w, "data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"NE\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":2,\"total_tokens\":5}}\n\ndata: [DONE]\n\n")
		flusher.Flush()
	}))
	t.Cleanup(server.Close)
	return server
}

func bridgeLine(id, kind string, simple bool, baseURL string) string {
	line, _ := json.Marshal(map[string]any{
		"id": id, "type": kind, "simple": simple,
		"model": map[string]any{"provider": "bench", "id": "bench-1", "name": "Bench", "api": "openai-completions", "baseUrl": baseURL + "/v1", "reasoning": false,
			"input": []string{"text"}, "contextWindow": 128000, "maxTokens": 4096, "cost": map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0}},
		"request": map[string]any{"messages": []any{map[string]any{"role": "user", "content": "hi", "timestamp": 0}}, "apiKey": "bridge-test-key"},
	})
	return string(line) + "\n"
}

type bridgeRun struct {
	stdin *io.PipeWriter
	lines chan providerBridgeReply
	done  chan int
}

func (r *bridgeRun) until(t *testing.T, id, kind string) []providerBridgeReply {
	t.Helper()
	var seen []providerBridgeReply
	timeout := time.After(testbudget.Wait(t))
	for {
		select {
		case reply, ok := <-r.lines:
			if !ok {
				t.Fatalf("bridge output ended before %s %s; saw %d replies", id, kind, len(seen))
			}
			if reply.ID == id {
				seen = append(seen, reply)
				if reply.Type == kind {
					return seen
				}
			}
		case <-timeout:
			t.Fatalf("no %s for %s; saw %v", kind, id, seen)
		}
	}
}

func writeBridge(t *testing.T, w io.Writer, line string) {
	t.Helper()
	if _, err := io.WriteString(w, line); err != nil {
		t.Fatal(err)
	}
}

// bridgeCallbackLine is bridgeLine with the caller's callbacks named, as the client sends them.
func bridgeCallbackLine(id, baseURL string, callbacks map[string]bool) string {
	var line map[string]any
	_ = json.Unmarshal([]byte(bridgeLine(id, "stream", true, baseURL)), &line)
	for name := range callbacks {
		line[name] = true
	}
	encoded, _ := json.Marshal(line)
	return string(encoded) + "\n"
}
