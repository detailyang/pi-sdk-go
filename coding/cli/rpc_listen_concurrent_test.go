//go:build unix

package cli

import (
	"strings"
	"testing"
)

func requireNoServerRace(t *testing.T, server *listenServer) {
	t.Helper()
	if strings.Contains(server.stderr(), "DATA RACE") {
		t.Fatalf("the server reported a data race:\n%s", server.stderr())
	}
}
