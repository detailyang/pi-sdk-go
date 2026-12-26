package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// fileTreeOf lists every path under root, relative to it, in lexical order.
func fileTreeOf(t *testing.T, root string) []string {
	t.Helper()
	var paths []string
	if err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if rel, err := filepath.Rel(root, path); err == nil && rel != "." {
			paths = append(paths, filepath.ToSlash(rel))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return paths
}

// lazyBundleHome is a PIG_HOME whose agent directory configures only the test-faux model.
func lazyBundleHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	agentDir := filepath.Join(home, "agent")
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	models := `{"providers":{"test-faux":{"baseUrl":"http://localhost:0","api":"test-faux","authHeader":false,"models":[{"id":"faux-1","name":"Test Faux","api":"test-faux","input":["text"],"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0},"contextWindow":128000,"maxTokens":4096}]}}}`
	if err := os.WriteFile(filepath.Join(agentDir, "models.json"), []byte(models), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// tryLazyBundleBuild runs one production build with the given flags in a fresh project, counting the SDK stages; startup selects the startup
// build, which reports a stage failure on stderr, over a replacement build, which reports it as a diagnostic.
func tryLazyBundleBuild(t *testing.T, args []string, startup bool, stage func() error) (*cliBuild, int) {
	t.Helper()
	root := t.TempDir()
	cwd, agentDir := filepath.Join(root, "project"), filepath.Join(root, "agent")
	for _, dir := range []string{cwd, agentDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PIG_HOME", agentDir)
	t.Setenv("PIG_CODING_AGENT_DIR", agentDir)
	t.Setenv("PIG_TEST_FAUX", "1")
	flags := parseArgs(append([]string{"--model", "test-faux/faux-1", "--print"}, args...))
	settings := codingagent.NewSettingsManager(cwd, agentDir)
	stages := 0
	builder := &cliRuntimeBuilder{
		mode: processAppMode(flags), flags: flags, agentDir: agentDir, launchCWD: cwd,
		settingsManager: settings, settingsDiagnostics: codingagent.CollectSettingsDiagnostics(settings),
		startupUIOptions: startupUIOptions(flags, false, cwd, agentDir, settings),
		trustStore:       codingagent.NewProjectTrustStore(agentDir), trustByCWD: map[string]bool{},
		stageExtensionSDKs: func() error { stages++; return stage() },
	}
	build, err := builder.buildResources(t.Context(), cliBuildInput{CWD: cwd, Startup: startup})
	if err != nil {
		t.Fatalf("startup build failed: %v", err)
	}
	t.Cleanup(func() {
		if build.Host != nil {
			build.Host.Shutdown("test")
		}
		build.Services.Close()
	})
	// A second build of the same process stages nothing again.
	if second, err := builder.buildResources(t.Context(), cliBuildInput{CWD: cwd}); err == nil {
		if second.Host != nil {
			second.Host.Shutdown("test")
		}
		second.Services.Close()
	}
	return build, stages
}

// lazyBundleExtension writes a one-file extension whose load starts an extension process.
func lazyBundleExtension(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "noop.ts")
	if err := os.WriteFile(path, []byte("export default function () {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// The extension SDKs are read only by extension builds and runtimes, so a build stages them once per process before it starts its first
// extension, and a build that starts none stages nothing.
func TestBuildStagesSDKsOnlyBeforeItStartsAnExtension(t *testing.T) {
	if _, stages := tryLazyBundleBuild(t, nil, true, func() error { return nil }); stages != 0 {
		t.Errorf("a build without extensions staged the SDKs %d times, want 0", stages)
	}
	if _, stages := tryLazyBundleBuild(t, []string{"-e", lazyBundleExtension(t)}, true, func() error { return nil }); stages != 1 {
		t.Errorf("a process whose builds load an extension staged the SDKs %d times, want 1", stages)
	}
}

// A replacement build stages while the mode owns the terminal, so its stage failure is a warning diagnostic of the build; the startup build
// prints the startup warning.
func TestReplacementBuildReportsSDKStageFailureAsADiagnostic(t *testing.T) {
	failure := errors.New("disk full")
	build, _ := tryLazyBundleBuild(t, []string{"-e", lazyBundleExtension(t)}, false, func() error { return failure })
	want := "extension SDK staging failed: disk full; extensions that need the SDK may fail to build; run 'pig diagnose' for detail"
	if !slices.ContainsFunc(build.ExtensionDiagnostics, func(d codingagent.AgentSessionRuntimeDiagnostic) bool {
		return d.Type == "warning" && d.Message == want
	}) {
		t.Fatalf("diagnostics %+v lack the stage failure %q", build.ExtensionDiagnostics, want)
	}
	_, stderr, _ := captureStdoutStderr(t, func() int {
		tryLazyBundleBuild(t, []string{"-e", lazyBundleExtension(t)}, true, func() error { return failure })
		return 0
	})
	if !strings.Contains(stderr, "pig: warning: extension SDK staging failed: disk full\n") {
		t.Fatalf("the startup build did not print the stage failure; stderr:\n%s", stderr)
	}
}
