package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

func TestExtensionLoadDiagnosticsMatchUpstreamFormat(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.ts")
	diagnostics := extensionLoadDiagnostics([]error{
		&subprocess.ExtensionLoadError{Name: "boom", Path: "/ext/boom", Err: errors.New("register boom")},
		&subprocess.ExtensionLoadError{Name: missing, Path: missing, Err: extensionPathMissingError{path: missing}},
		errors.New(`embedded cell "c": missing binary path`),
	})
	want := []string{
		`Failed to load extension "/ext/boom": Failed to load extension: register boom`,
		`Failed to load extension "` + missing + `": Extension path does not exist: ` + missing,
		`Failed to load extension: embedded cell "c": missing binary path`,
	}
	if len(diagnostics) != len(want) {
		t.Fatalf("diagnostics = %#v", diagnostics)
	}
	for i := range want {
		if diagnostics[i].Type != "error" || diagnostics[i].Message != want[i] {
			t.Fatalf("diagnostic %d = %#v, want error %q", i, diagnostics[i], want[i])
		}
	}
}

// Upstream resource-loader.ts reports a missing local -e path as
// "Extension path does not exist: <path>".
func TestCLIExtensionConfigsReportMissingPath(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.ts")
	configs := cliExtensionConfigs(missing)
	if len(configs) != 1 {
		t.Fatalf("configs = %#v", configs)
	}
	if err := configs[0].ResolveError(); err == nil || err.Error() != "Extension path does not exist: "+missing {
		t.Fatalf("resolve error = %v", err)
	}
}

type startupRun struct {
	err    error
	stdout string
	stderr string
}

func runPigStartup(t *testing.T, binary, home, agentDir, cwd, stdin string, args ...string) startupRun {
	t.Helper()
	testenv.RequireSubprocess(t, "pig-cli")
	cmd := exec.Command(binary, append([]string{"--model", "test-faux/faux-1", "--offline"}, args...)...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "HOME="+home, "PIG_HOME="+filepath.Join(home, "pig"), "PIG_CODING_AGENT_DIR="+agentDir, "PIG_TEST_FAUX=1")
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return startupRun{err: err, stdout: stdout.String(), stderr: stderr.String()}
}

func requireUpstreamExtensionFailure(t *testing.T, run startupRun, wantErrors ...string) {
	t.Helper()
	var exitErr *exec.ExitError
	if !errors.As(run.err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("startup error = %v, want exit status 1\nstderr:\n%s", run.err, run.stderr)
	}
	lines := strings.Split(strings.TrimSpace(run.stderr), "\n")
	if lines[len(lines)-1] != `Hint: Start without extensions using "pig -ne".` {
		t.Fatalf("stderr does not end with the -ne hint:\n%s", run.stderr)
	}
	for _, want := range wantErrors {
		if !strings.Contains(run.stderr, "\n"+want) && !strings.HasPrefix(run.stderr, want) {
			t.Fatalf("stderr lacks %q:\n%s", want, run.stderr)
		}
	}
}

// Upstream discovers <dir>/index.js as the extension path and names that file
// in load errors. PiG loads the directory but reports the discovered file.
func TestAutoDiscoveredIndexExtensionReportsEntryFile(t *testing.T) {
	agentDir := t.TempDir()
	broken := filepath.Join(agentDir, "extensions", "brokendir")
	entry := filepath.Join(broken, "index.js")
	writeStartupFixtureFile(t, entry, "export default function () { throw new Error(\"register boom\"); }\n")
	configs := collectTopLevelExtensionConfigs(filepath.Join(agentDir, "extensions"), nil, "user")
	if len(configs) != 1 || configs[0].Name != "brokendir" || configs[0].Source != broken {
		t.Fatalf("configs = %#v, want the brokendir directory selected", configs)
	}
	host := subprocess.NewHost(t.TempDir())
	defer host.Shutdown("test done")
	_, errs := host.LoadAll(t.Context(), configs)
	diagnostics := extensionLoadDiagnostics(errs)
	want := `Failed to load extension "` + entry + `": Failed to load extension: `
	if len(diagnostics) != 1 || !strings.HasPrefix(diagnostics[0].Message, want) {
		t.Fatalf("diagnostics = %#v, want prefix %q", diagnostics, want)
	}
}

// Upstream resolves a -e directory with a "pi" manifest as a Package: each
// entry its manifest yields is its own extension with CLI provenance, and a
// manifest whose directory entry holds no extension loads nothing.
func TestCLIExtensionConfigsLoadEachPackageDirectoryEntry(t *testing.T) {
	root := t.TempDir()
	extension := "export default function extension(pi) {}\n"
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pkg := filepath.Join(root, "pkg")
	write(filepath.Join(pkg, "package.json"), `{"pi":{"extensions":["./extensions"]}}`)
	write(filepath.Join(pkg, "extensions", "alpha.ts"), extension)
	write(filepath.Join(pkg, "extensions", "beta.js"), extension)
	write(filepath.Join(pkg, "extensions", "gamma", "index.ts"), extension)
	empty := filepath.Join(root, "empty")
	write(filepath.Join(empty, "package.json"), `{"pi":{"extensions":["./extensions"]}}`)
	write(filepath.Join(empty, "extensions", "README.md"), "nothing\n")

	configs := cliExtensionConfigs(pkg)
	var sources []string
	for _, config := range configs {
		if err := config.ResolveError(); err != nil {
			t.Fatalf("config %s did not resolve: %v", config.Name, err)
		}
		if info := config.SourceInfo; info.Source != "cli" || info.Scope != "temporary" {
			t.Fatalf("config %s source info = %#v, want CLI provenance", config.Name, config.SourceInfo)
		}
		sources = append(sources, config.Source)
	}
	want := []string{
		filepath.Join(pkg, "extensions", "alpha.ts"),
		filepath.Join(pkg, "extensions", "beta.js"),
		filepath.Join(pkg, "extensions", "gamma", "index.ts"),
	}
	if !slices.Equal(sources, want) {
		t.Fatalf("sources = %v, want %v", sources, want)
	}
	if configs := cliExtensionConfigs(empty); len(configs) != 0 {
		t.Fatalf("empty directory entry loaded %#v, want nothing", configs)
	}
}

// Upstream auto-discovery loads each entry an extension directory's manifest
// declares; an index among several entries is its own entry, not the whole
// directory.
func TestTopLevelExtensionDirectoryLoadsEachManifestEntry(t *testing.T) {
	autoDir := filepath.Join(t.TempDir(), "extensions")
	dir := filepath.Join(autoDir, "multi")
	for name, content := range map[string]string{
		"package.json": `{"pi":{"extensions":["./index.ts","./other.ts"]}}`,
		"index.ts":     "export default function extension(pi) {}\n",
		"other.ts":     "export default function extension(pi) {}\n",
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	configs := collectTopLevelExtensionConfigs(autoDir, nil, "user")
	if len(configs) != 2 {
		t.Fatalf("configs = %#v, want one per manifest entry", configs)
	}
	for _, config := range configs {
		if err := config.ResolveError(); err != nil {
			t.Fatalf("config %s did not resolve: %v", config.Name, err)
		}
	}
}
