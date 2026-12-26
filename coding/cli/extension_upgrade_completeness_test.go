//go:build !pig_strip_extension_sdk_go

package cli

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk/upgrade"
)

// The four extension shapes of one real failure: an SDK that changed Context.ConfigHome and SendMessageOptions.TriggerTurn under extensions that call them in
// statement and in expression position, and the Context getters that gained an error, in functions that cannot return it. The sources are written for this test.
var oldShapeExtensions = map[string]string{
	"ask": `package ask

import sdk "github.com/Pi-in-Go/PiG/extensions/sdk"

func agents(home string) string { return home + "/agents" }

func agentDir(ctx sdk.Context) string { return agents(ctx.ConfigHome()) }

func Extension() *sdk.Extension {
	ext := sdk.New("ask")
	ext.Command("dir", "Show the agent directory", func(ctx sdk.Context, args string) error {
		ctx.Notify(agentDir(ctx), "info")
		return nil
	})
	return ext
}
`,
	"web-search": `package websearch

import sdk "github.com/Pi-in-Go/PiG/extensions/sdk"

func Extension() *sdk.Extension {
	ext := sdk.New("web-search")
	ext.Command("search", "Search the web", func(ctx sdk.Context, args string) error {
		return ctx.SendMessage("search", args, true, sdk.SendMessageOptions{TriggerTurn: true})
	})
	return ext
}
`,
	"context-info": `package contextinfo

import (
	"fmt"
	"path/filepath"

	sdk "github.com/Pi-in-Go/PiG/extensions/sdk"
)

func overlayPath(ctx sdk.Context) string { return filepath.Join(ctx.ConfigHome(), "prompt-overlays.json") }

func footer(ctx sdk.Context) string {
	usage := ctx.GetContextUsage()
	active := ctx.GetActiveTools()
	all := ctx.GetAllTools()
	thinking := ctx.GetThinkingLevel()
	if usage == nil {
		return thinking
	}
	return fmt.Sprint(len(active), len(all), thinking, overlayPath(ctx))
}

func Extension() *sdk.Extension {
	ext := sdk.New("context-info")
	ext.Command("context", "Show the context", func(ctx sdk.Context, args string) error {
		ctx.Notify(footer(ctx), "info")
		return nil
	})
	return ext
}
`,
	"subagent": `package subagent

import sdk "github.com/Pi-in-Go/PiG/extensions/sdk"

type dispatch struct{ ParentSessionID string }

func loadHistory(home, id string) (int, error) { return len(home) + len(id), nil }

func launch(ctx sdk.Context, d *dispatch) {
	if d.ParentSessionID == "" {
		d.ParentSessionID = ctx.GetSessionID()
	}
	go func() {
		if n, err := loadHistory(ctx.ConfigHome(), ctx.GetSessionID()); err != nil || n < 0 {
			ctx.Notify("history", "warning")
		}
	}()
	for !ctx.IsIdle() {
	}
}

func Extension() *sdk.Extension {
	ext := sdk.New("subagent")
	ext.Command("launch", "Launch an agent", func(ctx sdk.Context, args string) error {
		launch(ctx, &dispatch{})
		return nil
	})
	return ext
}
`,
}

// writeOldShapeExtensions writes each shape as a Go extension module under dir, written for SDK 0.4.1, and returns the directories in name order.
func writeOldShapeExtensions(t *testing.T, dir string) []string {
	t.Helper()
	var dirs []string
	for _, name := range []string{"ask", "context-info", "subagent", "web-search"} {
		extension := filepath.Join(dir, name)
		writeStartupFixtureFile(t, filepath.Join(extension, "extension.go"), oldShapeExtensions[name])
		writeStartupFixtureFile(t, filepath.Join(extension, "go.mod"), "module example.com/"+name+"\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.4.1\n")
		dirs = append(dirs, extension)
	}
	return dirs
}

// upgradeCommandFor is the command the notice must print for these extension directories: each path as the shell of the platform reads it. A path outside the plain set (a space, or the "~" of a Windows 8.3 temp directory such as RUNNER~1) is quoted, so the printed words are not the raw paths.
func upgradeCommandFor(dirs []string) string {
	words := []string{"pig", "extension", "upgrade"}
	for _, dir := range dirs {
		words = append(words, commandWord(dir))
	}
	return strings.Join(words, " ")
}

func useRepositorySDK(t *testing.T) string {
	t.Helper()
	configRoot := t.TempDir()
	t.Setenv("PIG_HOME", configRoot)
	root, err := filepath.Abs(filepath.Join("..", "..", "extensions", "sdk"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PIG_SDK_GO_ROOT", root)
	return configRoot
}

// A compile error the extension already had is listed with its path, and a Windows path holds a colon of its own (the drive), so the message a rewrite build repeats is not the
// text after the third colon: the build of the rewritten extension must still know it, on every platform.
func TestRewriteBuildKnowsAnExistingCompileErrorUnderAWindowsPath(t *testing.T) {
	const message = `cannot use "not an int" (untyped string constant) as int value in variable declaration`
	result := &upgrade.Result{Errors: []string{`C:\Users\runneradmin\Temp\broken\extension.go:14:13: ` + message}}
	output := []byte("# example.com/ask\n" + `C:\Users\RUNNER~1\Temp\pig-upgrade-check-1\0.go:17:13: ` + message + "\n")
	check := classifyRewriteBuild(errors.New("exit status 1"), output, t.TempDir(), nil, result)
	if len(check.Unexpected) != 0 {
		t.Fatalf("the compile error the extension already had was unexpected: %v", check.Unexpected)
	}
	output = append(output, []byte(`C:\Users\RUNNER~1\Temp\pig-upgrade-check-1\0.go:18:2: a new error`+"\n")...)
	if check = classifyRewriteBuild(errors.New("exit status 1"), output, t.TempDir(), nil, result); len(check.Unexpected) != 1 {
		t.Fatalf("a new compile error must stay unexpected: %v", check.Unexpected)
	}
}
