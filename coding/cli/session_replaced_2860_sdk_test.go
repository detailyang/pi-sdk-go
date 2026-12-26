package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
	"github.com/Pi-in-Go/PiG/internal/toolchain"
)

// replaced2860Fixtures returns the -e argument of each SDK realization of testdata/session-replaced-2860: the Node, Python and Lisp modules, and the Go and Rust executables built from their testdata sources.
func replaced2860Fixtures(t *testing.T) map[string]string {
	t.Helper()
	for _, tool := range []string{"node", "python3", "cargo"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is required for the SDK realizations of #2860: %v", tool, err)
		}
	}
	if _, err := exec.LookPath(toolchain.SBCLExecutable(runtime.GOOS, exec.LookPath)); err != nil {
		t.Fatalf("sbcl is required for the Lisp SDK realization of #2860: %v", err)
	}
	lisp, err := filepath.Abs(filepath.Join("testdata", "session-replaced-2860.lisp"))
	if err != nil {
		t.Fatal(err)
	}
	node, err := filepath.Abs(filepath.Join("testdata", "session-replaced-2860.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	python, err := filepath.Abs(filepath.Join("testdata", "session-replaced-2860.py"))
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"node":   node,
		"python": python,
		"go":     buildGoSDKFixture(t, "session-replaced-2860-go"),
		"rust":   buildRustSDKFixture(t, "session-replaced-2860-rs"),
		"lisp":   lisp,
	}
}

// runReplaced2860 runs pig in print mode with the fixture and messages, and returns the fixture's log with each process id replaced by its first-seen ordinal.
func runReplaced2860(t *testing.T, bin, fixture string, messages ...string) []string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "2860.log")
	// The prompt template "echo" ("/echo Alice" expands to "reply with exactly: expanded Alice") that the expand-it command sends to the replacement Session.
	prompts := filepath.Join(dir, "prompts")
	if err := os.MkdirAll(prompts, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prompts, "echo.md"), []byte("reply with exactly: expanded $1"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"--no-extensions", "--no-skills", "--no-prompt-templates", "--prompt-template", prompts, "--session-dir", filepath.Join(dir, "sessions"), "--model", "test-faux/faux-1", "-e", fixture, "-p"}
	// A blocked extension keeps pig running, so each run has a bound.
	ctx := testbudget.Context(t)
	cmd := exec.CommandContext(ctx, bin, append(args, messages...)...)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "PIG_HOME="+filepath.Join(dir, "home"), "PIG_CODING_AGENT_DIR="+filepath.Join(dir, "agent"), "PIG_TEST_FAUX=1",
		"PIG_TEST_2860_LOG="+log, "PIG_TEST_2860_MARKS="+filepath.Join(dir, "marks.json"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pig -p %q: %v\n%s", messages, err, out)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	ordinals := map[string]int{}
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		// Python's text-mode files end lines with CRLF on Windows; TrimSpace above strips only the last line's CR, which would give the final record's process id a different key.
		line = strings.TrimRight(line, "\r")
		name, pid, found := strings.Cut(line, ":")
		if found && (name == "start" || name == "shutdown" || name == "with") {
			if _, seen := ordinals[pid]; !seen {
				ordinals[pid] = len(ordinals) + 1
			}
			line = name + ":" + strconv.Itoa(ordinals[pid])
		}
		lines = append(lines, line)
	}
	return lines
}
