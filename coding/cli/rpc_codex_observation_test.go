package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"testing"
)

// The first assistant message_start of `pig --mode rpc` over Codex SSE must equal Pi 0.87.1's. The oracle
// (coding/testdata/rpc33-observation/providers/openai-codex-responses/probe.mjs) ran the real Pi CLI against the same
// wire fixtures; Pi is deterministic there, so every Go run must reproduce it. PIG_D82_ORACLE_RUNS raises the run count.

const codexRPCOraclePath = "../../coding/testdata/rpc33-observation/providers/openai-codex-responses/pi.json"

func codexRPCOracleRuns(t *testing.T) int {
	t.Helper()
	runs := 20
	if value := os.Getenv("PIG_D82_ORACLE_RUNS"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 {
			t.Fatalf("PIG_D82_ORACLE_RUNS=%q", value)
		}
		runs = parsed
	}
	return runs
}

type codexRPCStart struct {
	Content    json.RawMessage `json:"content"`
	StopReason string          `json:"stopReason"`
	ResponseID *string         `json:"responseId"`
	Usage      struct {
		TotalTokens int `json:"totalTokens"`
	} `json:"usage"`
}

// codexRPCServer answers requests alternately with the fixture (tool call) and a text reply that ends the run. A pending
// fixture sends headers first and its body only after release is closed, that is after the RPC start was observed.
func codexRPCServer(t *testing.T, mode, fixture string, release <-chan struct{}) *httptest.Server {
	t.Helper()
	text := "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"r2\"}}\n\n" +
		"event: response.output_item.added\ndata: {\"type\":\"response.output_item.added\",\"output_index\":0,\"item\":{\"type\":\"message\",\"id\":\"m2\",\"role\":\"assistant\",\"status\":\"in_progress\",\"content\":[]}}\n\n" +
		"event: response.output_item.done\ndata: {\"type\":\"response.output_item.done\",\"output_index\":0,\"item\":{\"type\":\"message\",\"id\":\"m2\",\"role\":\"assistant\",\"status\":\"completed\",\"content\":[{\"type\":\"output_text\",\"text\":\"ok\",\"annotations\":[]}]}}\n\n" +
		"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"r2\",\"status\":\"completed\"}}\n\n"
	var mu sync.Mutex
	count := 0
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		mu.Lock()
		count++
		first := count%2 == 1
		mu.Unlock()
		body := text
		if first {
			body = fixture
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		const head = "HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\n"
		if mode == "buffered" || !first {
			// One write, like Node's res.writeHead + res.end(body).
			_, _ = fmt.Fprintf(conn, "%sContent-Length: %d\r\n\r\n%s", head, len(body), body)
			return
		}
		_, _ = io.WriteString(conn, head+"Transfer-Encoding: chunked\r\n\r\n")
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = fmt.Fprintf(conn, "%x\r\n%s\r\n0\r\n\r\n", len(body), body)
	}))
	server.Start()
	t.Cleanup(server.Close)
	return server
}
