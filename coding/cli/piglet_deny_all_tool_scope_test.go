package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
)

// newAnthropicScopeProvider is an Anthropic Messages endpoint that records the tool names of each request it receives
// and answers with a short text reply.
func newAnthropicScopeProvider(t *testing.T) *scopeProvider {
	t.Helper()
	provider := &scopeProvider{recorded: make(chan struct{}, 1)}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	provider.url = "http://" + listener.Addr().String()
	provider.server = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		names := []string{}
		for _, tool := range body.Tools {
			names = append(names, tool.Name)
		}
		provider.record(names)
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range [][2]string{
			{"message_start", `{"type":"message_start","message":{"id":"m","type":"message","role":"assistant","content":[],"model":"fake","usage":{"input_tokens":1,"output_tokens":0}}}`},
			{"content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`},
			{"content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}`},
			{"content_block_stop", `{"type":"content_block_stop","index":0}`},
			{"message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`},
			{"message_stop", `{"type":"message_stop"}`},
		} {
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event[0], event[1])
		}
	})}
	go func() { _ = provider.server.Serve(listener) }()
	t.Cleanup(func() { _ = provider.server.Close() })
	return provider
}
