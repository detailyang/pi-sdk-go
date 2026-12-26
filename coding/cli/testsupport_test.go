package cli

// Entry points the `pig` command line used to reach kept code. Only tests call them now.

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	extsource "github.com/Pi-in-Go/PiG/coding/extension/source"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/nodepath"
	"github.com/Pi-in-Go/PiG/internal/packagemanager"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
	"github.com/Pi-in-Go/PiG/tui"
	"golang.org/x/term"
)

// reportArgDiagnostics writes diagnostics like Pi main.ts: red "Error: " and
// yellow "Warning: " lines on stderr, colored only for a terminal. It reports
// whether any diagnostic is an error, which exits with status 1.
func reportArgDiagnostics(w io.Writer, diagnostics []argDiagnostic, color bool) bool {
	hasError := false
	for _, diagnostic := range diagnostics {
		label, sgr := "Warning: ", "\x1b[33m"
		if diagnostic.Type == "error" {
			writeCLIError(w, diagnostic.Message, color)
			hasError = true
			continue
		}
		text := label + diagnostic.Message
		if color {
			text = codingagent.ChalkApply(sgr, "\x1b[39m", text)
		}
		_, _ = fmt.Fprintln(w, text) // Best effort: stderr has no fallback channel.
	}
	return hasError
}

func chalkGreen(text string) string { return chalkStyle("\x1b[32m", "\x1b[39m", text) }

func samePath(a, b string) bool {
	aa, err1 := nodepath.Resolve(a)
	bb, err2 := nodepath.Resolve(b)
	return err1 == nil && err2 == nil && aa == bb
}

func collectStartupThemePaths(cwd, agentDir string, sm *codingagent.SettingsManager) []string {
	global := sm.GetGlobalSettings()
	paths := collectTopLevelResourcePaths(filepath.Join(agentDir, "themes"), global.Themes, "themes")
	for _, pkg := range global.Packages {
		root := packagemanager.InstalledPathForConfiguredSource(cwd, sm.AgentDir(), sm, pkg.Source, false)
		if packagemanager.ConfiguredPackageNeedsInstall(packagemanager.ConfiguredPackage{Source: pkg, InstalledPath: root}) {
			continue
		}
		items, err := packagemanager.CollectPackageResourceItems(root, packagemanager.ConfiguredPackage{Source: pkg, Scope: "user", InstalledPath: root}, false)
		if err != nil {
			continue
		}
		for _, item := range items {
			if item.ResourceType == "themes" && item.Enabled {
				paths = append(paths, item.Path)
			}
		}
	}
	return dedupStrings(paths)
}

// loadSubprocessExtensions starts the already-resolved canonical extension set
// and returns every extension that failed to load. Callers own the failure
// policy: session startup exits on them as upstream main.ts does.
func loadSubprocessExtensions(ctx context.Context, cwd string, mode extension.ExtensionMode, registry *codingagent.ModelRegistry, configs []subprocess.ExtConfig, embedded []subprocess.EmbeddedCell, reloadConfigs func() []subprocess.ExtConfig) ([]extension.Extension, *subprocess.Host, *subprocess.UIBridge, []error) {
	return loadFinalSubprocessExtensions(ctx, cwd, mode, registry, configs, embedded, reloadConfigs, nil, nil)
}

// configureHTTPDispatcherFromSettings applies the runtime settings to the ai
// package: httpProxy, httpIdleTimeoutMs onto the net/http idle dispatcher, and
// retry.provider maxRetries/maxRetryDelayMs onto the provider retry transport.
func configureHTTPDispatcherFromSettings(sm *codingagent.SettingsManager) error {
	if sm == nil {
		return ai.ConfigureHTTPDispatcher(ai.DefaultHTTPIdleTimeoutMs)
	}
	if err := ai.ApplyHTTPProxySettings(sm.GetGlobalSettings().HTTPProxy); err != nil {
		return err
	}
	// upstream: main.ts configureHttpDispatcher(settingsManager.getHttpIdleTimeoutMs()); retry.provider.timeoutMs is only the request timeoutMs (sdk.ts buildRequestOptions).
	timeoutMs, err := sm.GetHttpIdleTimeoutMs()
	if err != nil {
		return err
	}
	if err := ai.ConfigureHTTPDispatcher(timeoutMs); err != nil {
		return err
	}
	// retry.provider.maxRetries / maxRetryDelayMs drive the provider retry
	// transport (upstream sdk.ts passes both into retryProviderRequest).
	pr := sm.GetProviderRetrySettings()
	maxRetries := 0 // unset: provider-retry.ts:109 `options.maxRetries ?? 0`
	if pr.MaxRetries != nil {
		maxRetries = *pr.MaxRetries
	}
	return ai.ConfigureProviderRetry(maxRetries, pr.MaxRetryDelayMs)
}

// newPackageRun is the run of a process in mode: capture and announce in interactive mode, inherit otherwise (main.ts:861-870).
func newPackageRun(mode appMode) *packageRun {
	if mode != appModeInteractive {
		return nil
	}
	run := &packageRun{output: packagemanager.CommandOutputCapture}
	run.announce.Store(true)
	return run
}
func packageManagerFor(cwd string, sm *codingagent.SettingsManager, progress packagemanager.ProgressCallback) *packagemanager.PackageManager {
	manager := packagemanager.NewPackageManager(packagemanager.PackageManagerOptions{CWD: cwd, SettingsManager: sm})
	manager.SetProgressCallback(progress)
	return manager
}

func modelRef(model codingagent.RuntimeModel) string { return model.Provider + "/" + model.ID }

// ResolveCliModel delegates CLI and auth model selection to the shared resolver.
func ResolveCliModel(cliProvider, cliModel, cliThinking string, inlineAPIKey bool, runtime codingagent.ModelResolverRuntime) ResolveCliModelResult {
	return codingagent.ResolveCliModel(cliProvider, cliModel, cliThinking, inlineAPIKey, runtime)
}

// newStartupModelRuntime is a runtime over a fixed model list whose availability is its providers' configured auth.
func newStartupModelRuntime(models []codingagent.RuntimeModel, hasAuth func(providerID string) bool) *startupModelRuntime {
	rt := &startupModelRuntime{loaded: models, hasAuth: hasAuth, auth: map[string]bool{}}
	rt.availableOf = func(models []codingagent.RuntimeModel) []codingagent.RuntimeModel {
		return slices.DeleteFunc(slices.Clone(models), func(model codingagent.RuntimeModel) bool { return !rt.HasConfiguredAuth(model.Provider) })
	}
	return rt
}

func resolveStartupSessionSelection(flags Args, launchCWD, sessionDir string) (startupSessionSelection, error) {
	return resolveStartupSessionSelectionIn(flags, canonicalStartupDir(launchCWD), sessionDir)
}

// resolveStartupSessionSelectionIn is resolveStartupSessionSelection for a launch directory that is already canonical, such as
// canonicalProcessCWD's.
func resolveStartupSessionSelectionIn(flags Args, launchCWD, sessionDir string) (startupSessionSelection, error) {
	return resolveStartupSessionSelectionWarning(flags, launchCWD, sessionDir, func(id string) {
		color := chalkColorLevel(environMap(os.Environ()), os.Args[1:], term.IsTerminal(int(os.Stdout.Fd()))) > 0
		fmt.Fprintln(os.Stderr, formatSessionCreationWarning(id, color))
	})
}

// startupUIOptions returns the options for prompts shown before Session selection: the Session picker, the missing-cwd prompt, and the project trust prompt.
// They read manager's merged settings, and an interactive --use-theme is applied to manager first, as Pi's startup settings manager does (main.ts:656,666-667).
func startupUIOptions(flags Args, interactive bool, cwd, agentDir string, manager *codingagent.SettingsManager) codingagent.StartupUIOptions {
	if interactive && flags.UseTheme != nil {
		manager.ApplyOverrides(codingagent.ThemeOverride(*flags.UseTheme))
	}
	options := codingagent.StartupUIOptions{
		AgentDir: agentDir,
		Settings: manager.Get(),
	}
	// pig additive (D92): a Piglet that strips themes loads no custom theme, also before Session selection.
	if !pigstrip.Has(pigstrip.ListFeatures, pigstrip.Themes) {
		options.ThemePaths = collectStartupThemePaths(cwd, agentDir, manager)
	}
	return options
}

// initTheme is theme.ts:756 initTheme(themeName?, enableWatcher = false) for a process without an interactive theme controller.
// An empty name is the system theme (`themeName ?? SYSTEM_THEME_NAME`; an explicitly empty name fails to load and falls back to the same theme).
// No theme is registered yet, so loadTheme resolves the name as loadThemeJson does (theme.ts:551-571, 631-640): the system theme, then a built-in theme, then `<name>.json` in the agent's themes directory by file name, not by the theme's JSON name.
// A built-in name therefore ignores a custom file of the same name, and any load failure selects the system theme without starting the watcher (theme.ts:756-770).
// With enableWatcher the loaded theme's directory is watched for edits (theme.ts startThemeWatcher), as the config selector does (config-selector.ts:22).
func initTheme(themeName string, enableWatcher bool) {
	agentDir := codingagent.AgentDir()
	name := themeName
	if name == "" {
		name = tui.SystemThemeName
	}
	switch name {
	case tui.SystemThemeName, "dark", "light":
		tui.SetTheme(name)
	default:
		path := filepath.Join(agentDir, "themes", name+".json")
		theme, err := tui.LoadThemeFile(path)
		if err != nil {
			tui.SetTheme(tui.SystemThemeName)
			return
		}
		// The registry keys a theme by its JSON name; Pi's global theme is this file's theme whatever that name is.
		tui.ActiveThemeRegistry().AddFile(theme, path)
		tui.SetThemeByName(theme.Name)
	}
	if enableWatcher {
		closeThemeWatcher()
		themeWatcher = tui.StartThemeWatcher(context.Background(), filepath.Join(agentDir, "themes"), nil)
	}
}

// closeThemeWatcher stops the theme watcher initTheme started.
func closeThemeWatcher() {
	if themeWatcher != nil {
		themeWatcher.Close()
		themeWatcher = nil
	}
}

func collectSkillInputs(cwd, agentDir string, sm *codingagent.SettingsManager, flags Args, ambientScopes *[]string, resolvers ...extsource.ResolveFunc) []string {
	return collectSkillInputsIn(codingagent.NewAgentsSkillScan(cwd), cwd, agentDir, sm, flags, ambientScopes, resolvers...)
}

// stopAnnouncing ends the stderr announcements, as the command line did when its TUI began to draw.
func (r *packageRun) stopAnnouncing() {
	if r != nil {
		r.announce.Store(false)
	}
}
