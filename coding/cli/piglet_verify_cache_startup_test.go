package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/piglet/signature"
	"github.com/Pi-in-Go/PiG/coding/pigletbuild"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// buildSignedFauxPigletBinary runs a real `pig piglet build --format binary --sign-key` of a Piglet with no extensions
// whose default model is test-faux/faux-1, with HOME and PIG_HOME isolated, and returns the signed Binary.
func buildSignedFauxPigletBinary(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The isolated HOME must not move the Go caches: the build compiles against the caller's module and build caches.
	for _, key := range []string{"GOPATH", "GOMODCACHE", "GOCACHE"} {
		value, err := exec.Command("go", "env", key).Output()
		if err != nil {
			t.Fatalf("go env %s: %v", key, err)
		}
		t.Setenv(key, strings.TrimSpace(string(value)))
	}
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("USERPROFILE", filepath.Join(root, "home"))
	t.Setenv("PIG_HOME", filepath.Join(root, "home", ".pig"))
	// Go makes downloaded module-cache files read-only by default, which would prevent t.TempDir from removing them.
	t.Setenv("GOFLAGS", strings.TrimSpace(os.Getenv("GOFLAGS")+" -modcacherw"))
	pigletPath := filepath.Join(root, "faux.yaml")
	writeStartupFixtureFile(t, pigletPath, "name: faux\nmodel:\n  provider: test-faux\n  name: faux-1\n")
	keyPath := filepath.Join(root, "author.key")
	if _, err := signature.GenerateKey(keyPath); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "pig-faux")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	var stdout, stderr bytes.Buffer
	if code := pigletbuild.RunPigletBuildCommand([]string{pigletPath, "--format", "binary", "--builder", "native", "--out", binary, "--sign-key", keyPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("pig piglet build exit %d\nstdout:\n%s\nstderr:\n%s", code, &stdout, &stderr)
	}
	return binary
}

// runFauxPigletPrompt runs `-p "What is 20+22?"` in binary against the test-faux provider, offline, with home as HOME
// and home/.pig as PIG_HOME. It returns the exit code, stdout and stderr.
func runFauxPigletPrompt(t *testing.T, binary, home string) (int, string, string) {
	t.Helper()
	cmd := exec.CommandContext(testbudget.Context(t), binary, "--no-session", "-p", "What is 20+22?")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"PIG_HOME="+filepath.Join(home, ".pig"), "PIG_CODING_AGENT_DIR="+filepath.Join(home, ".pig", "agent"), "PI_CODING_AGENT_DIR="+filepath.Join(home, ".pi", "agent"),
		"PIG_TEST_FAUX=1", "PIG_OFFLINE=1")
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, stdout.String(), stderr.String()
	case errors.As(err, &exit):
		return exit.ExitCode(), stdout.String(), stderr.String()
	default:
		t.Fatalf("run %s: %v", binary, err)
		return 0, "", ""
	}
}
