package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// freshHomeToolchainEnv keeps the language toolchains and their caches, which a
// user's machine has, and drops every variable that could point pig at this
// checkout or at an existing config root.
func freshHomeToolchainEnv(t *testing.T) []string {
	t.Helper()
	realHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=" + os.Getenv("PATH"), "TERM=dumb"}
	keep := []string{"TMPDIR", "GOPATH", "GOPROXY", "GOSUMDB", "GOTOOLCHAIN", "GOFLAGS", "UV_CACHE_DIR", "UV_PYTHON_INSTALL_DIR", "SSL_CERT_FILE", "CARGO_TARGET_DIR"}
	if runtime.GOOS == "windows" {
		// Every Windows session has these. Without TEMP and TMP a process's
		// temporary directory is the Windows directory, which a user cannot
		// write, and programs locate the system through SystemRoot. Toolchains
		// live in the profile's application data: uv's managed Pythons in
		// APPDATA, the Store Python aliases in LOCALAPPDATA. PiG keeps no
		// configuration there.
		keep = append(keep, "SystemRoot", "SystemDrive", "windir", "TEMP", "TMP", "PATHEXT", "ComSpec", "APPDATA", "LOCALAPPDATA")
	}
	for _, key := range keep {
		if value := os.Getenv(key); value != "" {
			env = append(env, key+"="+value)
		}
	}
	for key, fallback := range map[string]string{"CARGO_HOME": ".cargo", "RUSTUP_HOME": ".rustup"} {
		value := os.Getenv(key)
		if value == "" {
			value = filepath.Join(realHome, fallback)
		}
		env = append(env, key+"="+value)
	}
	out, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	caches := strings.Fields(string(out))
	if len(caches) != 2 {
		t.Fatalf("go env GOCACHE GOMODCACHE = %q", out)
	}
	return append(env, "GOCACHE="+caches[0], "GOMODCACHE="+caches[1])
}

// runFreshHomePig bounds each run by the go test deadline alone: a fresh HOME
// has no build cache, and a cold Cargo build of the SDK's dependencies on a
// loaded machine outlasts the default test budget.
func runFreshHomePig(t *testing.T, binary string, env []string, home, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Dir = dir
	testenv.DisableGoTelemetryForChild(t, home)
	cmd.Env = append(append([]string(nil), env...), "HOME="+home)
	if runtime.GOOS == "windows" {
		// os.UserHomeDir, and Node's os.homedir, read USERPROFILE on Windows.
		cmd.Env = append(cmd.Env, "USERPROFILE="+home)
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("pig %s: %v\n%s", strings.Join(args, " "), err, output)
	}
	return string(output)
}
