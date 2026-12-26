//go:build !pig_strip_self_update

package cli

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func releaseManifestServer(t *testing.T, manifest string) *httptest.Server {
	t.Helper()
	return signedManifestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(manifest)) }))
}
