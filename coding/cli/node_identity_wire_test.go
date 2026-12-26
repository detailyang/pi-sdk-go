package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// piIdentity matches values Pi sends to identify itself: pi.dev, a bare "pi"
// or "Pi", pi-coding-agent, and pi/<version> or "pi (<platform>...)" user agents.
var piIdentity = regexp.MustCompile(`(?i)(^pi$|^pi[ /(]|pi\.dev|^pi-coding-agent$)`)

type identityRecorder struct {
	mu       sync.Mutex
	requests []http.Header
}

func newIdentityRecorder(t *testing.T) (*identityRecorder, *httptest.Server) {
	t.Helper()
	recorder := &identityRecorder{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		recorder.mu.Lock()
		recorder.requests = append(recorder.requests, r.Header.Clone())
		recorder.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"id\":\"x\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"ok\"},\"finish_reason\":null}]}\n\n"+
			"data: {\"id\":\"x\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":1,\"total_tokens\":2}}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(server.Close)
	return recorder, server
}

func (r *identityRecorder) snapshot() []http.Header {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]http.Header(nil), r.requests...)
}

// realNodeDir names the directory of the node executable itself: the test
// runs with a temporary HOME, under which a version-manager shim cannot resolve.
func realNodeDir(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("node", "-p", "process.execPath").Output()
	if err != nil {
		t.Fatalf("node is required for the Node extension runtime: %v", err)
	}
	return filepath.Dir(strings.TrimSpace(string(out)))
}
