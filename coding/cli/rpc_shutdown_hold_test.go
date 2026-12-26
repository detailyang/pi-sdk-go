//go:build unix

package cli

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// awaitRPCReport waits until the fixture's report lists event. The tests below leave stdout unread, so they cannot wait on a notification.
func awaitRPCReport(t *testing.T, report, event string) {
	t.Helper()
	deadline := time.Now().Add(testbudget.Wait(t))
	for !slices.Contains(readRPCShutdownReport(t, report), event) {
		if time.Now().After(deadline) {
			t.Fatalf("the extension never reported %q", event)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func readRPCShutdownReportFile(report string) []string {
	data, _ := os.ReadFile(report)
	return strings.Fields(string(data))
}
