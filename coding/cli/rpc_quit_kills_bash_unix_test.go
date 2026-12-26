//go:build unix

package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// readTwoPIDs waits for pidFile to contain two decimal PIDs (the shell and its
// descendant, written atomically via rename so a partial line is never read)
// and registers cleanup SIGKILLs for both.
func readTwoPIDs(t *testing.T, pidFile string) (shellPID, childPID int) {
	t.Helper()
	deadline := time.Now().Add(testbudget.Wait(t))
	for {
		data, err := os.ReadFile(pidFile)
		if err == nil {
			fields := strings.Fields(string(data))
			if len(fields) == 2 {
				p1, err1 := strconv.Atoi(fields[0])
				p2, err2 := strconv.Atoi(fields[1])
				if err1 == nil && err2 == nil && p1 > 0 && p2 > 0 {
					t.Cleanup(func() {
						_ = syscall.Kill(p2, syscall.SIGKILL)
						_ = syscall.Kill(p1, syscall.SIGKILL)
					})
					return p1, p2
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("pid file %s did not appear with two pids within %s", pidFile, testbudget.Wait(t))
		}
		time.Sleep(15 * time.Millisecond)
	}
}

// shellSingleQuote quotes s for POSIX sh.
func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// longBashCommandWithChild starts a long-lived descendant (`sleep 300`) under
// the shell, writes "<shell_pid> <child_pid>" atomically to pidFile, and waits.
func longBashCommandWithChild(pidFile string) string {
	q := shellSingleQuote(pidFile)
	qTmp := shellSingleQuote(pidFile + ".tmp")
	return fmt.Sprintf("sleep 300 & child=$!; printf '%%s %%s\\n' \"$$\" \"$child\" > %s && mv %s %s; wait", qTmp, qTmp, q)
}

func assertProcessesGone(t *testing.T, what string, pids ...int) {
	t.Helper()
	ctx := testbudget.Context(t)
	for _, pid := range pids {
		if err := waitProcessExit(ctx, pid); err != nil {
			t.Errorf("%s: pid %d still alive after exit: %v", what, pid, err)
		}
	}
}
