package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const noHomeChildEnv = "PIG_TEST_NO_HOME_DIRECTORY_CHILD"

// noHomeDirectoryMessage is what Node's os.homedir() throws where no HOME is set and the user database has no entry for the process's user.
const noHomeDirectoryMessage = "A system error occurred: uv_os_homedir returned ENOENT (no such file or directory)"

// noHomeDirectoryEnvironment is a pig environment with no home variable: HOME and, for Windows, USERPROFILE are gone, and the config root and agent directory are named, as
// PIG_HOME is the way to run PiG without a home directory.
func noHomeDirectoryEnvironment(t *testing.T) []string {
	t.Helper()
	root := t.TempDir()
	var environment []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(name) {
		case "HOME", "USERPROFILE", "PIG_HOME", "PIG_CODING_AGENT_DIR", "XDG_CONFIG_HOME":
		default:
			environment = append(environment, kv)
		}
	}
	return append(environment, "PIG_HOME="+filepath.Join(root, "pighome"), "PIG_CODING_AGENT_DIR="+filepath.Join(root, "agent"), "PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic", "PIG_OFFLINE=1")
}

// piHomedirThrows is a Node preload that makes os.homedir() throw the SystemError Node throws where no HOME is set and the user database has no entry for the process's user, so Pi's behavior there can
// be run on any host: no environment variable can remove the user database's entry for the test's user.
const piHomedirThrows = `const os = require("node:os");
os.homedir = () => {
  const error = new Error("` + noHomeDirectoryMessage + `");
  error.name = "SystemError";
  error.code = "ERR_SYSTEM_ERROR";
  throw error;
};
`

// TestNoHomeDirectoryPiCrashesAtImportWherePiGRunsResourceFreeCommands pins both sides of D200 (docs/parity/divergences/D200.md). With no home directory Pi's load fails in every mode, `--version` and `list`
// included, with Node's uncaught SystemError and exit status 1: tools-manager.ts:11 evaluates getBinDir() at import, which expands the agent directory through normalizePath, and normalizePath asks for the
// home directory before it looks at its input (utils/paths.ts:89). PiG, whose PIG_HOME needs no home directory, runs those commands and fails with the same error only where Pi's home lookup would run: the
// resource loading of TestStartupFailsWhereNoHomeDirectoryExists.
func TestNoHomeDirectoryPiCrashesAtImportWherePiGRunsResourceFreeCommands(t *testing.T) {
	if testing.Short() {
		t.Skip("runs Pi and the command line in child processes")
	}
	piCLI, err := filepath.Abs("../../extensions/sdk-ts/node_modules/@earendil-works/pi-coding-agent/dist/cli.js")
	if err != nil {
		t.Fatal(err)
	}
	preload := filepath.Join(t.TempDir(), "homedir-throws.cjs")
	if err := os.WriteFile(preload, []byte(piHomedirThrows), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--version"}, {"list"}} {
		t.Run(args[0], func(t *testing.T) {
			pi := exec.CommandContext(t.Context(), "node", append([]string{"--require", preload, piCLI}, args...)...)
			pi.Env = noHomeDirectoryEnvironment(t)
			pi.Env = append(pi.Env, "PI_CODING_AGENT_DIR="+filepath.Join(t.TempDir(), "agent"))
			pi.Dir = t.TempDir()
			var piStdout, piStderr bytes.Buffer
			pi.Stdout, pi.Stderr = &piStdout, &piStderr
			err := pi.Run()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(piStderr.String(), noHomeDirectoryMessage) || piStdout.Len() != 0 {
				t.Fatalf("Pi %v with no home directory: %v\nstdout: %s\nstderr: %s\nwant exit status 1, Node's message on stderr and nothing on stdout", args, err, &piStdout, &piStderr)
			}
			mode := map[string]string{"--version": "version", "list": "list"}[args[0]]
			child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestStartupFailsWhereNoHomeDirectoryExists$")
			child.Env = append(noHomeDirectoryEnvironment(t), noHomeChildEnv+"="+mode)
			child.Dir = t.TempDir()
			var stdout, stderr bytes.Buffer
			child.Stdout, child.Stderr = &stdout, &stderr
			if err := child.Run(); err != nil {
				t.Fatalf("PiG %v with no home directory (D200: Pi crashes at import, PiG runs it): %v\nstdout: %s\nstderr: %s", args, err, &stdout, &stderr)
			}
			if strings.Contains(stderr.String(), noHomeDirectoryMessage) {
				t.Errorf("PiG %v reports %q on stderr:\n%s", args, noHomeDirectoryMessage, &stderr)
			}
		})
	}
}
