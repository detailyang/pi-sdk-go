package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding/extension/host/runtimecell"
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	"github.com/Pi-in-Go/PiG/extensions/sdk/upgrade"
)

// oldExtensionSource is an extension written for SDK 0.2.0: its getter returns one value and its option is a bool.
const oldExtensionSource = `package ask

import sdk "github.com/Pi-in-Go/PiG/extensions/sdk"

func Extension() *sdk.Extension {
	ext := sdk.New("ask")
	ext.Command("id", "Show the session", func(ctx sdk.Context, args string) error {
		id := ctx.GetSessionID()
		return ctx.SendMessage("id", id, true, sdk.SendMessageOptions{TriggerTurn: true})
	})
	return ext
}
`

func writeOldExtension(t *testing.T, dir string) {
	t.Helper()
	writeStartupFixtureFile(t, filepath.Join(dir, "extension.go"), oldExtensionSource)
	writeStartupFixtureFile(t, filepath.Join(dir, "go.mod"), "module example.com/ask\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.4.1\n")
}

func driftFailure(files ...string) error {
	var drifts []runtimecell.Drift
	for _, file := range files {
		drifts = append(drifts, runtimecell.Drift{Rule: upgrade.RuleContextGetters, Symbol: "Context.GetSessionID", Old: "func() string", New: "func() (string, error)", Since: "0.3.0", Rewrites: true, File: file, Line: 9, Count: 1})
	}
	return &runtimecell.BuildFailure{Summary: "go build: written for an older SDK (Context.GetSessionID changed)", Cause: "go build: written for an older SDK (Context.GetSessionID)", Drift: drifts}
}

// A packed cell fails as one build, and every extension in it gets that failure. Only the extension whose file the compiler named is written for an older SDK.
func TestSDKDriftNamesOnlyTheExtensionWhoseFileFailed(t *testing.T) {
	root := t.TempDir()
	ask, healthy := filepath.Join(root, "ask"), filepath.Join(root, "healthy")
	configs := []subprocess.ExtConfig{{Name: "ask", Source: ask}, {Name: "healthy", Source: healthy}}
	failure := driftFailure(filepath.Join(ask, "extension.go"))
	errs := []error{
		&subprocess.ExtensionLoadError{Name: "ask", Path: ask, Err: failure},
		&subprocess.ExtensionLoadError{Name: "healthy", Path: healthy, Err: failure},
		errors.New("embedded cell: unrelated"),
	}
	items := sdkDriftOf(t.Context(), nil, errs, configs, nil)
	if len(items) != 1 || items[0].Name != "ask" || items[0].Source != ask {
		t.Fatalf("items = %+v, want only ask", items)
	}
	// A failure with no drift is not drift.
	plain := []error{&subprocess.ExtensionLoadError{Name: "ask", Path: ask, Err: &runtimecell.BuildFailure{Summary: "go build: x", Cause: "x"}}}
	if items := sdkDriftOf(t.Context(), nil, plain, configs, nil); len(items) != 0 {
		t.Fatalf("items = %+v", items)
	}
}

// Two copies of one extension share a name; the drift is the copy whose file the compiler named.
func TestSDKDriftFindsTheSameNamedCopyThatFailed(t *testing.T) {
	root := t.TempDir()
	current, stale := filepath.Join(root, "current", "ask"), filepath.Join(root, "stale", "ask")
	configs := []subprocess.ExtConfig{{Name: "ask", Source: current}, {Name: "ask", Source: stale}}
	failure := driftFailure(filepath.Join(stale, "extension.go"))
	errs := []error{&subprocess.ExtensionLoadError{Name: "ask", Path: current, Err: failure}, &subprocess.ExtensionLoadError{Name: "ask", Path: stale, Err: failure}}
	if items := sdkDriftOf(t.Context(), nil, errs, configs, nil); len(items) != 1 || items[0].Source != stale {
		t.Fatalf("items = %+v, want only the stale copy", items)
	}
}

// fakeUpgrader records upgrades and answers from a table.
func fakeUpgrader(t *testing.T, status extensionUpgradeStatus, built bool) (*extensionUpgrader, *[]string) {
	t.Helper()
	var upgraded []string
	u := newExtensionUpgrader(t.TempDir())
	u.now = func() time.Time { return time.Date(2026, 10, 8, 12, 0, 0, 0, time.UTC) }
	u.analyze = func(_ context.Context, config subprocess.ExtConfig) (*upgrade.Result, error) {
		upgraded = append(upgraded, config.Name)
		path := filepath.Join(config.Source, "extension.go")
		return &upgrade.Result{Files: []upgrade.FileChange{{Path: path, Before: []byte("before\n"), After: []byte("after\n"), Rewrites: []upgrade.Rewrite{{Rule: upgrade.RuleContextGetters, Symbol: "Context.GetSessionID", Line: 3}}}}}, nil
	}
	u.check = func(context.Context, subprocess.ExtConfig, *upgrade.Result) (rewriteCheck, error) {
		return rewriteCheck{Built: true}, nil
	}
	u.rebuild = func(context.Context, subprocess.ExtConfig) error {
		if !built {
			return errors.New("compile failed")
		}
		return nil
	}
	_ = status
	return u, &upgraded
}

func driftedExtensions(t *testing.T, names ...string) []extensionDrift {
	t.Helper()
	var items []extensionDrift
	for _, name := range names {
		dir := filepath.Join(t.TempDir(), name)
		writeStartupFixtureFile(t, filepath.Join(dir, "extension.go"), "before\n")
		config := subprocess.ExtConfig{Name: name, Source: dir, RuntimeLanguage: "go", EntrypointKind: "factory"}
		items = append(items, extensionDrift{Name: name, Source: dir, Config: config, Drift: []upgrade.Drift{{Symbol: "Context.GetSessionID", Old: "func() string", New: "func() (string, error)", Since: "0.3.0", Rewrites: true}}})
	}
	return items
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// A POSIX shell reads a backslash as an escape, so a path holding one prints quoted; Windows paths use it as the separator and stay plain (and a "~" in one, as in the 8.3 name RUNNER~1, is quoted on both).
func TestCommandWordQuotesForTheShellOfThePlatform(t *testing.T) {
	for _, tc := range []struct{ goos, word, want string }{
		{"linux", `/tmp/a\b`, `'/tmp/a\b'`},
		{"darwin", `/tmp/a\b`, `'/tmp/a\b'`},
		{"linux", "/tmp/my ext", "'/tmp/my ext'"},
		{"linux", "/tmp/it's", `'/tmp/it'\''s'`},
		{"linux", "/tmp/ext-1_a.b", "/tmp/ext-1_a.b"},
		{"windows", `C:\Users\me\ext`, `C:\Users\me\ext`},
		{"windows", `C:\Users\RUNNER~1\ext`, `"C:\Users\RUNNER~1\ext"`},
		{"windows", `C:\Users\my name\ext`, `"C:\Users\my name\ext"`},
	} {
		if got := commandWordFor(tc.goos, tc.word); got != tc.want {
			t.Errorf("commandWordFor(%s, %s) = %s, want %s", tc.goos, tc.word, got, tc.want)
		}
	}
}
