//go:build unix

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// idleShutdownFactory is a conventional Go factory (a packed runtime cell member, D20). The primary member requests shutdown from a goroutine while the session is idle; every member logs its session_shutdown.
const idleShutdownFactory = `package %[1]s

import (
	"os"
	"time"

	sdk "github.com/Pi-in-Go/PiG/extensions/sdk"
)

func logLine(s string) {
	f, err := os.OpenFile(os.Getenv("SP_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		_, _ = f.WriteString(s + "\n")
		_ = f.Close()
	}
}

func Extension() *sdk.Extension {
	e := sdk.New(%[1]q)
	// returned closes once ctx.Shutdown() returned and "after" was logged. The primary member's session_shutdown handler waits for it before it logs, because the SDK answers the call on one goroutine and runs the handler on another; a host that blocks the call until the handler ran never closes it, and the 5 s bound ends the wait (a hang detector, not a delay).
	returned := make(chan struct{})
	if %[2]v {
		e.OnSessionStart(func(ctx sdk.Context, _ map[string]any) (any, error) {
			go func() {
				time.Sleep(300 * time.Millisecond)
				logLine("before")
				ctx.Shutdown()
				logLine("after")
				close(returned)
			}()
			return nil, nil
		})
	}
	e.OnSessionShutdown(func(ctx sdk.Context, _ map[string]any) (any, error) {
		if %[2]v {
			select {
			case <-returned:
			case <-time.After(5 * time.Second):
			}
		}
		logLine(%[1]q + ":session_shutdown")
		return nil, nil
	})
	return e
}
`

func writeIdleShutdownFactory(t *testing.T, name string, requests bool) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	mod := "module example.test/" + name + "\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.0.0\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(mod), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "extension.go"), []byte(fmt.Sprintf(idleShutdownFactory, name, requests)), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}
