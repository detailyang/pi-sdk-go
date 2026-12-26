//go:build unix

package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func exitLogLines(t *testing.T, agentDir string) []string {
	t.Helper()
	data, err := os.ReadFile(codingagent.ExitLogPath(agentDir))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}
