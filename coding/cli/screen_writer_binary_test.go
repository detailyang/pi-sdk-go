// SPDX-FileCopyrightText: Copyright Michael Kinsy
// SPDX-License-Identifier: MIT

package cli

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The parts of a JSON or RPC run that differ between two runs of the same command: the session's id, alone and in its file's name, and the times:
// when a message was made, and how long a turn took (durationMs, which the faux model's reply makes 0 in most runs and 1 in some).
var screenWriterRunVarying = regexp.MustCompile(`[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}|\d{4}-\d{2}-\d{2}T\d{2}[:-]\d{2}[:-]\d{2}[.-]\d{3}Z|"timestamp":\d+|"durationMs":\d+`)

// A function of the screen writer in an allocation profile's string table: one of internal/screenwriter, or one of the tui's named for it.
var screenWriterFunction = regexp.MustCompile(`github\.com/Pi-in-Go/PiG/(?:internal/screenwriter\.[\w.()*]+|[\w/]+\.[\w.()*]*ScreenWriter[\w.()*]*)`)

// Two runs of one command differ in their times and in nothing else that screenWriterRunVarying has to cover. The two lines are an RPC
// run's end of the assistant's message as two runs of the same command wrote it while the machine was busy: the first run's turn took
// 1 ms and five of the eleven after it 0 ms, and TestNoScreenWriterOutsideInteractiveMode/rpc compared the durations.
func TestScreenWriterRunVaryingCoversTheTimes(t *testing.T) {
	const first = `{"type":"message_end","message":{"role":"assistant","stopReason":"stop","timestamp":1794513125383,"durationMs":1,"thinkingLevel":"off"}}`
	const later = `{"type":"message_end","message":{"role":"assistant","stopReason":"stop","timestamp":1794513129017,"durationMs":0,"thinkingLevel":"off"}}`
	a, b := screenWriterRunVarying.ReplaceAllString(first, "<varies>"), screenWriterRunVarying.ReplaceAllString(later, "<varies>")
	if a != b {
		t.Errorf("two runs that differ only in their times compare as different:\n%s\n%s", a, b)
	}
	if !strings.Contains(a, `"stopReason":"stop"`) || !strings.Contains(a, `"thinkingLevel":"off"`) {
		t.Errorf("more than the times is left out of the comparison: %s", a)
	}
}

// runForScreenWriter runs pig with args and PIG_TUI_SCREEN_WRITER set to variable ("unset" leaves it out), and returns what it wrote to
// stdout and stderr and the screen writer's functions in its allocation profile. A run with stdin is an RPC run: it is sent stdin and
// ends when its agent has ended and stdin is closed.
func (f *startupFixture) runForScreenWriter(ctx context.Context, t *testing.T, variable, stdin string, args ...string) (output string, functions []string) {
	t.Helper()
	dir, err := os.MkdirTemp(f.tmp, "profile-")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(ctx, f.binary, args...)
	command.Dir = f.cwd
	command.Env = append(measuredEnvironment(os.Environ()), "TMPDIR="+f.tmp, "PIG_HOME="+f.home, "PIG_CODING_AGENT_DIR="+f.agentDir, "PIG_PROFILE=allocs", "PIG_PROFILE_DIR="+dir, "GODEBUG=memprofilerate=1",
		"GOMAXPROCS=1", "PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic")
	if variable != "unset" {
		command.Env = append(command.Env, "PIG_TUI_SCREEN_WRITER="+variable)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(input, stdin); err != nil {
		t.Fatal(err)
	}
	if stdin == "" {
		_ = input.Close()
	}
	var wrote strings.Builder
	reader := bufio.NewReader(stdout)
	for {
		line, err := reader.ReadString('\n')
		wrote.WriteString(line)
		if stdin != "" && strings.Contains(line, `"type":"agent_end"`) {
			_ = input.Close()
		}
		if err != nil {
			break
		}
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("pig %v: %v\n%s%s", args, err, wrote.String(), stderr.String())
	}
	files, _ := filepath.Glob(filepath.Join(dir, "pig-*-allocs.pprof"))
	if len(files) != 1 {
		t.Fatalf("want one allocation profile, got %v", files)
	}
	file, err := os.Open(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	unpacked, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := io.ReadAll(unpacked)
	// The profile holds the package initializers: the process's terminal is built by one.
	if err != nil || !bytes.Contains(profile, []byte("/tui.newProcessTerminal")) {
		t.Fatalf("allocation profile %s: %v; it does not hold the tui's initializer", files[0], err)
	}
	// stderr names the profile's file, which differs by run.
	return wrote.String() + strings.ReplaceAll(stderr.String(), files[0], "<profile>"), screenWriterFunction.FindAllString(string(profile), -1)
}
