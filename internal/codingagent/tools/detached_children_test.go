package tools

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/sessionenv"
)

const detachedChildSleepEnv = "PIG_TEST_DETACHED_CHILD_SLEEP"

// TestDetachedChildSleepHelper is the child process TestTrackedShellKillsAStartedShell starts.
func TestDetachedChildSleepHelper(t *testing.T) {
	if os.Getenv(detachedChildSleepEnv) == "" {
		t.Skip("helper process")
	}
	time.Sleep(time.Minute)
}

// The kill and a shell start share one lock: the start registers the shell before the kill can run, so the kill finds
// it. A shell started between its spawn and its registration would outlive pig.
func TestTrackedShellKillsAStartedShell(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestDetachedChildSleepHelper$")
	cmd.Env = append(os.Environ(), detachedChildSleepEnv+"=1")
	setProcessGroup(cmd)
	if err := startTrackedShell(cmd, nil); err != nil {
		t.Fatal(err)
	}
	defer releaseProcessGroup(cmd.Process)
	trackedDetachedChildren.mu.Lock()
	_, tracked := trackedDetachedChildren.processes[cmd.Process]
	trackedDetachedChildren.mu.Unlock()
	if !tracked {
		_ = cmd.Process.Kill()
		t.Fatal("a started shell is not tracked")
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	KillTrackedDetachedChildren()
	select {
	case <-waited:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the kill left the started shell running")
	}
	trackedDetachedChildren.mu.Lock()
	left := len(trackedDetachedChildren.processes)
	trackedDetachedChildren.mu.Unlock()
	if left != 0 {
		t.Fatalf("the kill kept %d tracked shells", left)
	}
}

// The end of one embedded session kills the shells that session started and no other session's (D671).
func TestSessionKillLeavesOtherSessionsShells(t *testing.T) {
	sessions := []*sessionenv.Session{sessionenv.New(nil), sessionenv.New(nil)}
	waited := make([]chan error, len(sessions))
	for i, session := range sessions {
		cmd := exec.Command(os.Args[0], "-test.run=^TestDetachedChildSleepHelper$")
		cmd.Env = append(os.Environ(), detachedChildSleepEnv+"=1")
		setProcessGroup(cmd)
		if err := startTrackedShell(cmd, session); err != nil {
			t.Fatal(err)
		}
		waited[i] = make(chan error, 1)
		go func() { waited[i] <- cmd.Wait(); UntrackDetachedChild(cmd.Process); releaseProcessGroup(cmd.Process) }()
		defer KillSessionDetachedChildren(session)
	}
	KillSessionDetachedChildren(sessions[0])
	select {
	case <-waited[0]:
	case <-time.After(10 * time.Second):
		t.Fatal("the session's shell still runs")
	}
	select {
	case <-waited[1]:
		t.Fatal("another session's shell was killed")
	case <-time.After(200 * time.Millisecond):
	}
}
