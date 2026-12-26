package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/coding/extension/host/runtimecell"
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	upgradeplan "github.com/Pi-in-Go/PiG/extensions/sdk/upgrade/plan"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/configroot"
	"github.com/Pi-in-Go/PiG/internal/lazyregexp"
	"github.com/Pi-in-Go/PiG/internal/pigsdklock"
)

// pig additive (D109): pig compiles Go extensions against its own SDK, so an SDK release can break an extension written for an older one. Pi loads extension source in process and has no counterpart.

// extensionDrift is one extension that failed to build and is written for an older SDK.
type extensionDrift struct {
	Name   string
	Source string
	Config subprocess.ExtConfig
	Drift  []upgradeplan.Drift
	// Plan is the type-checked plan of the upgrade when startup read the extension's types, else nil.
	Plan *upgradeplan.Result
}

// sdkDriftOf returns the extensions that failed to load and are written for an older SDK. A packed cell reports one build failure for every extension in it, so a drift counts for an extension only when a file it names is in that extension's source.
// The go command prints at most ten compile errors, a recorded failure can predate the classification, and an extension can have compile errors of its own beside the SDK changes. So with an upgrader, every Go source extension whose build failed is type checked against the current SDK with the rules the upgrade rewrites by, and it is offered when the plan finds any changed API it uses. known lists the extensions already found; they are not read again.
func sdkDriftOf(ctx context.Context, upgrader *extensionUpgrader, errs []error, configs []subprocess.ExtConfig, known []extensionDrift) []extensionDrift {
	var found []extensionDrift
	seen := func(source string) bool {
		same := func(item extensionDrift) bool { return item.Source == source }
		return slices.ContainsFunc(found, same) || slices.ContainsFunc(known, same)
	}
	for _, err := range errs {
		loadErr, ok := errors.AsType[*subprocess.ExtensionLoadError](err)
		if !ok {
			continue
		}
		failure, ok := errors.AsType[*runtimecell.BuildFailure](loadErr.Err)
		if !ok {
			continue
		}
		for _, config := range configs {
			if config.Name != loadErr.Name || config.Source == "" || seen(config.Source) {
				continue
			}
			roots := append([]string{config.Source}, config.GoWorkspaceModules...)
			var own []upgradeplan.Drift
			for _, drift := range failure.Drift {
				if pathWithinAny(drift.File, roots) {
					own = append(own, upgradeplan.Drift(drift))
				}
			}
			var plan *upgradeplan.Result
			if upgrader != nil && isGoSourceExtension(config) {
				if result, err := upgrader.analyze(ctx, config); err == nil {
					if drift := result.Drift(); len(drift) > 0 {
						own, plan = drift, result
					}
				}
			}
			// Two copies of one extension share its name: the drift belongs to the copy whose source holds the failing file, or whose types show it.
			if len(own) == 0 {
				continue
			}
			found = append(found, extensionDrift{Name: config.Name, Source: config.Source, Config: config, Drift: own, Plan: plan})
			break
		}
	}
	return found
}

// withUpgradeHints replaces the load error of each extension in drift with one that names the changed APIs and the command that upgrades it, so the line says what to do where the go command's own message says which line of code failed.
func withUpgradeHints(errs []error, drift []extensionDrift) []error {
	if len(drift) == 0 {
		return errs
	}
	hinted := make([]error, len(errs))
	for i, err := range errs {
		hinted[i] = err
		loadErr, ok := errors.AsType[*subprocess.ExtensionLoadError](err)
		if !ok {
			continue
		}
		for _, item := range drift {
			roots := append([]string{item.Source}, item.Config.GoWorkspaceModules...)
			if item.Name == loadErr.Name && (loadErr.Path == item.Source || pathWithinAny(loadErr.Path, roots)) {
				hinted[i] = &subprocess.ExtensionLoadError{Name: loadErr.Name, Path: loadErr.Path, Err: errors.New(upgradeHint(item))}
				break
			}
		}
	}
	return hinted
}

// upgradeHint is the one line a load error of a drifted extension reads: the first changed APIs and the exact command.
func upgradeHint(item extensionDrift) string {
	symbols := make([]string, len(item.Drift))
	for i, drift := range item.Drift {
		symbols[i] = drift.Symbol
	}
	slices.Sort(symbols)
	if len(symbols) > 2 {
		symbols = append(symbols[:2:2], fmt.Sprintf("and %d more", len(item.Drift)-2))
	}
	return "go build: written for an older SDK (" + strings.Join(symbols, ", ") + " changed); run: " + extensionUpgradeCommand([]extensionDrift{item})
}

func pathWithinAny(path string, roots []string) bool {
	path = canonicalPath(path)
	for _, root := range roots {
		root = canonicalPath(root)
		if path == root || strings.HasPrefix(path, root+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func canonicalPath(path string) string {
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	if physical, err := filepath.EvalSymlinks(path); err == nil {
		path = physical
	}
	return filepath.Clean(path)
}

// plainPOSIXWord and plainWindowsWord are the words the shell of the platform reads as written: "\" is plain only on Windows, where it separates path elements; a POSIX shell reads it as an escape.
var (
	plainPOSIXWord   = lazyregexp.New(`^[A-Za-z0-9_@%+=:,./-]+$`)
	plainWindowsWord = lazyregexp.New(`^[A-Za-z0-9_@%+=:,./\\-]+$`)
)

// backupNameUnsafe is a run of characters a backup directory name replaces with "_".
var backupNameUnsafe = lazyregexp.New(`[^A-Za-z0-9._-]+`)

func commandWord(word string) string { return commandWordFor(runtime.GOOS, word) }

// commandWordFor is word as the shell of goos reads it: unchanged when plain, else quoted.
func commandWordFor(goos, word string) string {
	if goos == "windows" {
		if plainWindowsWord.MatchString(word) {
			return word
		}
		return `"` + strings.ReplaceAll(word, `"`, `\"`) + `"`
	}
	if plainPOSIXWord.MatchString(word) {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// extensionUpgradeCommand is the exact command that upgrades the extensions.
func extensionUpgradeCommand(items []extensionDrift) string {
	words := []string{codingagent.AppName, "extension", "upgrade"}
	for _, item := range items {
		words = append(words, commandWord(item.Source))
	}
	return strings.Join(words, " ")
}

// extensionUpgradeStatus is the outcome of upgrading one extension.
type extensionUpgradeStatus string

const (
	upgradeUpToDate extensionUpgradeStatus = "up to date"
	upgradeUpgraded extensionUpgradeStatus = "upgraded"
	// upgradePartial is a real run that applied every rewrite with one safe form and left uses for the author: the extension builds once they are made.
	upgradePartial extensionUpgradeStatus = "partly upgraded"
	// upgradePreview is a dry run whose rewritten extension builds; upgradePreviewPartial one that builds once the listed uses are made.
	upgradePreview        extensionUpgradeStatus = "would upgrade"
	upgradePreviewPartial extensionUpgradeStatus = "would partly upgrade"
	upgradeManual         extensionUpgradeStatus = "needs manual changes"
	upgradeFailed         extensionUpgradeStatus = "failed"
	upgradeSkipped        extensionUpgradeStatus = "skipped"
)

// extensionUpgradeReport is what an upgrade did to one extension.
type extensionUpgradeReport struct {
	Name   string
	Source string
	Status extensionUpgradeStatus
	// Note explains a skipped or failed extension.
	Note   string
	Result *upgradeplan.Result
	// Unexpected are the build errors of the rewritten extension that the plan does not list.
	Unexpected []string
	// Backup is the directory that holds the files as they were.
	Backup string
	// Built is set when the upgraded extension compiled.
	Built bool
}

// rewriteCheck is the outcome of compiling an extension with a plan's rewrites applied.
type rewriteCheck struct {
	// Built is set when the rewritten extension compiled and linked.
	Built bool
	// Unexpected are the compile errors the plan neither rewrote nor listed, or the build's own failure when it printed none.
	Unexpected []string
}

// extensionUpgrader rewrites Go extensions written for an older SDK.
type extensionUpgrader struct {
	configRoot string
	// analyze reads the extension's types and plans the rewrites; check compiles the extension with them applied in a temporary directory; rebuild compiles it as startup does. They are seams for tests.
	analyze func(ctx context.Context, config subprocess.ExtConfig) (*upgradeplan.Result, error)
	check   func(ctx context.Context, config subprocess.ExtConfig, result *upgradeplan.Result) (rewriteCheck, error)
	rebuild func(ctx context.Context, config subprocess.ExtConfig) error
	now     func() time.Time
}

func newExtensionUpgrader(configRoot string) *extensionUpgrader {
	u := &extensionUpgrader{configRoot: configRoot, now: time.Now} //portlint:allow clock the backup directory is named for the real time of the upgrade; Pi has no counterpart (D109)
	u.analyze = u.analyzeExtension
	u.check = u.checkRewrite
	u.rebuild = u.rebuildExtension
	return u
}

// sdkDir is the Go SDK this binary stages under the upgrader's config root, or "" when it embeds none and the build resolves the SDK elsewhere.
func (u *extensionUpgrader) sdkDir() string {
	dir, err := pigsdklock.StagedSDKDir(u.configRoot, "go")
	if err != nil {
		return ""
	}
	return dir
}

func (u *extensionUpgrader) cacheRoot() string { return configroot.CacheRoot(u.configRoot) }

func isGoSourceExtension(config subprocess.ExtConfig) bool {
	return config.RuntimeLanguage == "go" && config.Source != ""
}

func isGoFactoryExtension(config subprocess.ExtConfig) bool {
	return isGoSourceExtension(config) && config.EntrypointKind == "factory" && config.Package != "" && config.Factory == "Extension"
}

func goExtensionOf(config subprocess.ExtConfig) runtimecell.GoExtension {
	hash := config.ContentHash
	if hash == "" {
		hash = config.Source
	}
	return runtimecell.GoExtension{
		Name: config.Name, Root: config.Source, ModulePath: config.ModulePath, Package: config.Package, Factory: config.Factory,
		Hash: hash, WorkspaceModules: slices.Clone(config.GoWorkspaceModules),
	}
}

// rebuildExtension compiles the extension as startup does, so the result is in the build cache.
func (u *extensionUpgrader) rebuildExtension(ctx context.Context, config subprocess.ExtConfig) error {
	if isGoFactoryExtension(config) {
		_, err := runtimecell.BuildGoPackedCellWithSDKRoot(ctx, u.cacheRoot(), "upgrade-"+config.Name, []runtimecell.GoExtension{goExtensionOf(config)}, u.sdkDir())
		return err
	}
	_, err := subprocess.NewBuilderWithConfigRoot(filepath.Join(u.cacheRoot(), "ext"), u.configRoot).BuildContext(ctx, config.Name, config.Source)
	return err
}

type backupManifest struct {
	Extension string       `json:"extension"`
	Source    string       `json:"source"`
	Created   string       `json:"created"`
	Files     []backupFile `json:"files"`
}

type backupFile struct {
	Path string `json:"path"`
	// Backup is the copy of the file as it was. A file the upgrade added has none: Added is set, and the original state is that the file did not exist.
	Backup string `json:"backup,omitempty"` //portlint:allow emptydrop PiG-only backup manifest read back by Go; an added file has no copy
	Added  bool   `json:"added,omitempty"`  //portlint:allow emptydrop PiG-only backup manifest read back by Go
}
