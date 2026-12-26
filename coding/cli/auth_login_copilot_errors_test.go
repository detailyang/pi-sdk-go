package cli

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

type loopbackTransport func(*http.Request) (*http.Response, error)

func (f loopbackTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// loopbackDefaultClient sends every request of http.DefaultClient to handler on a local listener, keeping the original host as the Host header.
func loopbackDefaultClient(t *testing.T, handler http.Handler) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	old := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: loopbackTransport(func(r *http.Request) (*http.Response, error) {
		out := r.Clone(r.Context())
		out.Host = r.URL.Host
		out.URL.Scheme = "http"
		out.URL.Host = server.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(out)
	})}
	t.Cleanup(func() { http.DefaultClient = old })
}
