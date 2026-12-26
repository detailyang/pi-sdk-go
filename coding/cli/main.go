// pig: Go-native port of pi-coding-agent.
//
// Distinct binary name and config root from upstream pi to avoid PATH
// collisions and shared-config corruption. See codingagent.ConfigRoot()
// for the on-disk layout (defaults to ~/.pig, override with $PIG_HOME).
//
// Usage:
//
//	pig [options] [prompt]
//
// Options:
//
//	--model <provider/model>    Model to use (default: from settings)
//	--agent <name>              Agent definition to load from <config>/agents/
//	--print <prompt>            Print mode: send prompt and print response, then exit
//	--no-extensions             Disable all extensions
//	-e <path>                   Load extension (can be repeated)
//	--skill <name>              Load a skill
//	--cwd <dir>                 Working directory (default: current dir)
//	--agent-dir <dir>           Agent config directory (default: <config>/agent)
//	--version                   Print version and exit
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/Pi-in-Go/PiG/internal/jsstring"
	"github.com/Pi-in-Go/PiG/internal/lazyregexp"
	"github.com/Pi-in-Go/PiG/internal/nodepath"

	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/coding/extension/host/cellpack"
	"github.com/Pi-in-Go/PiG/coding/extension/host/fusepack"
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	"github.com/Pi-in-Go/PiG/coding/extension/pigsdk"
	piglet "github.com/Pi-in-Go/PiG/coding/piglet"
	"github.com/Pi-in-Go/PiG/coding/pigletbuild/binarypiglet"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	_ "github.com/Pi-in-Go/PiG/internal/memprofrate" // pig additive (D627): its init turns heap-profile sampling off
	"github.com/Pi-in-Go/PiG/internal/resolvepath"
)

// PigVersion is pig's own release line. UpstreamVersion is the pi build this
// build targets (a release tag, or a pinned commit as 1.1.0+42a3497d), and
// UpstreamPackageVersion the version that build's package.json files report.
// The literals live in internal/coding/pigversion/pigversion.go, generated
// from .upstream/pin;
// coding/upstream.go aliases it, so the parity runner (and this constant)
// can import it without depending on package main.
const (
	PigVersion      = coding.PigVersion
	UpstreamVersion = coding.UpstreamVersion
	// UpstreamPackageVersion is what Pi's own `--version` and user agent report.
	UpstreamPackageVersion = coding.UpstreamPackageVersion
	Version                = coding.Version

	startupSDKLockTimeout = 2 * time.Second
)

// Build is the git commit/tag, set via -ldflags at build time.
var Build = "dev"

// pig divergence (D39): PigletBinaryVersion is the baked release identity.
var PigletBinaryVersion string

// selfUpdateVersion uses the baked release version when present.
func selfUpdateVersion() string {
	if codingagent.PigletBinaryRelease != "" {
		return codingagent.PigletBinaryRelease
	}
	return PigVersion
}

// ─── Extension Loading ────────────────────────────────────────────────────────

// ─── Resource Loading ────────────────────────────────────────────────────────────

// loadSkills loads ordered skill inputs, validates descriptions, and returns
// first-wins definitions with their diagnostics for the interactive listing: each
// input's load and validation warnings, then the name collisions (skills.ts loadSkills
// returns [...allDiagnostics, ...collisionDiagnostics], which only interactive mode shows).
// A missing named skill remains an error.
func loadSkills(skillInputs []string, noSkills bool) ([]*codingagent.SkillDef, []extension.ResourceDiagnostic, error) {
	if noSkills || len(skillInputs) == 0 {
		return nil, nil, nil
	}
	var skillDefs []*codingagent.SkillDef
	var warnings []extension.ResourceDiagnostic
	for _, input := range skillInputs {
		if input == "" {
			continue
		}
		if _, err := os.Stat(input); err == nil {
			loaded, err := codingagent.LoadSkills(codingagent.LoadSkillsOptions{AgentDir: codingagent.DefaultAgentDir(), SkillPaths: []string{input}})
			if err != nil {
				return skillDefs, nil, err
			}
			warnings = append(warnings, loaded.Diagnostics...)
			skillDefs = append(skillDefs, loaded.Skills...)
			continue
		}
		def, err := codingagent.LoadSkill(codingagent.DefaultSkillsDir(), input)
		if err != nil {
			return skillDefs, nil, fmt.Errorf("--skill %q: %w", input, err)
		}
		for _, diagnostic := range codingagent.SkillDiagnostics(def) {
			warnings = append(warnings, extension.ResourceDiagnostic{Type: extension.DiagnosticWarning, Message: diagnostic, Path: def.FilePath})
		}
		if jsstring.Trim(def.Description) != "" {
			skillDefs = append(skillDefs, def)
		}
	}
	defs, collisions := codingagent.DeduplicateSkillsWithDiagnostics(skillDefs)
	return defs, append(warnings, collisions...), nil
}

// ─── Initial Message ──────────────────────────────────────────────────────────

// ─── Main ─────────────────────────────────────────────────────────────────────

// pigletBinary is what the running executable says about its baked Piglet. The production path passes runningPigletBinary();
// tests pass their own value, so the guard and the overlay resolution run unchanged without package state to swap.
type pigletBinary struct {
	// Is reports whether the executable is a Piglet Binary.
	Is bool
	// Name is the baked Piglet's name; it is read only to word a refusal.
	Name func() string
	// OverlayBase is the baked Piglet as the base of an overlay when the Binary accepts overlays (D202), else nil. It is read
	// only when a Piglet was selected.
	OverlayBase func() *piglet.OverlayBase
}

func runningPigletBinary() pigletBinary {
	return pigletBinary{Is: binarypiglet.IsPigletBinary(), Name: binarypiglet.Name, OverlayBase: binarypiglet.OverlayBase}
}

// resolvePigletExtConfigs resolves a piglet's extension origins to
// subprocess.ExtConfig entries. An extension that does not resolve stays in the
// result as an unresolved config, so the host reports it as an extension load
// failure beside the ones that loaded, as Pi's loadExtensions records every
// failed extension in path order (loader.ts:684-696) and main.ts reports each
// one (main.ts:799-802). The configs keep the Piglet's declaration order.
// Returns nil if no extensions have origins.
func resolvePigletExtConfigs(p *piglet.Piglet) []subprocess.ExtConfig {
	// ResolveExtensions yields one resolved extension or one error for each
	// entry with origins, in declaration order.
	resolved, errs := piglet.ResolveExtensions(p)
	var configs []subprocess.ExtConfig
	for _, ext := range p.Extensions {
		if len(ext.Origins) == 0 {
			continue
		}
		if len(resolved) > 0 && resolved[0].Entry.Name == ext.Name {
			r := resolved[0]
			resolved = resolved[1:]
			cfg, _, err := subprocess.ResolveExtConfigWithIdentity(r.Path, r.Entry.Name)
			if err != nil {
				cfg = subprocess.UnresolvedExtConfig(r.Path, err)
			}
			configs = append(configs, cfg)
			continue
		}
		if len(errs) > 0 {
			configs = append(configs, unresolvedPigletExtConfig(p, ext.Name, errs[0]))
			errs = errs[1:]
		}
	}
	return configs
}

// unresolvedPigletExtConfig reports an extension whose origins did not resolve
// at the Piglet file. Its name stays unique per entry, so merging the startup
// configs keeps one failure for each unresolved extension.
func unresolvedPigletExtConfig(p *piglet.Piglet, name string, err error) subprocess.ExtConfig {
	path := pigletExtensionFailurePath(p)
	cfg := subprocess.UnresolvedExtConfig(path, err)
	cfg.Name = path + "#" + name
	return cfg
}

// pigletExtensionFailurePath names the Piglet file for an extension that has no
// resolved path to report.
func pigletExtensionFailurePath(p *piglet.Piglet) string {
	if path := p.SourcePath(); path != "" {
		return path
	}
	return p.Name
}

// undoBinaryStrip removes the runtime strip entries the Binary recorded from its baked Piglet at startup; entries a strip build
// tag compiled out stay, since their shims recorded them first.
var undoBinaryStrip = func() {}

// droppedBinaryMembers names the extensions compiled into the Binary (fused, or embedded as prebuilt cells) that an overlay
// removed with extends.remove.extensions, so the Binary does not start them. It is process-fixed like pigstrip's state and nil
// unless an overlay was resolved.
//
// pig additive (D202): an overlay removes a baked member as an extends child removes an inherited one.
var droppedBinaryMembers map[string]bool

// overlayRemovedFrontend reports whether the active Piglet is an overlay that removed the frontend the Binary compiled in.
func overlayRemovedFrontend(p *piglet.Piglet) bool {
	if p == nil {
		return false
	}
	_, overlay := p.OverlayOf()
	return overlay && !p.HasFrontend()
}

func fusedConfigsForPiglet(p *piglet.Piglet) []subprocess.ExtConfig {
	if p == nil || len(p.Extensions) == 0 {
		return nil
	}
	wanted := make(map[string]struct{}, len(p.Extensions))
	for _, ext := range p.Extensions {
		wanted[ext.Name] = struct{}{}
	}
	var out []subprocess.ExtConfig
	for _, cfg := range fusepack.FusedConfigs() {
		if _, ok := wanted[cfg.Name]; ok {
			out = append(out, cfg)
		}
	}
	return out
}

// withoutDroppedMembers removes the members an overlay removed from the embedded cells, and the cells left with none.
func withoutDroppedMembers(cells []subprocess.EmbeddedCell) []subprocess.EmbeddedCell {
	if len(droppedBinaryMembers) == 0 {
		return cells
	}
	out := make([]subprocess.EmbeddedCell, 0, len(cells))
	for _, cell := range cells {
		cell.Extensions = slices.DeleteFunc(slices.Clone(cell.Extensions), func(ext subprocess.EmbeddedExtension) bool { return droppedBinaryMembers[ext.Name] })
		if len(cell.Extensions) > 0 {
			out = append(out, cell)
		}
	}
	return out
}

func embeddedCellsFromCellpack(cells []cellpack.LoadedCell) []subprocess.EmbeddedCell {
	out := make([]subprocess.EmbeddedCell, 0, len(cells))
	for _, cell := range cells {
		exts := make([]subprocess.EmbeddedExtension, len(cell.Extensions))
		for i, ext := range cell.Extensions {
			exts[i] = subprocess.EmbeddedExtension{Name: ext.Name, Hash: ext.Hash, Source: ext.Source}
		}
		out = append(out, subprocess.EmbeddedCell{Language: cell.Language, Key: cell.Key, Strategy: cell.Strategy, BinaryPath: cell.BinaryPath, Extensions: exts})
	}
	return out
}

// pigletModelSpec returns a model spec string from the piglet's model
// config, or "" if not set. The returned spec follows the standard
// "provider/name" convention and can be passed to resolveModel().
func pigletModelSpec(p *piglet.Piglet) string {
	if p == nil || p.Model == nil {
		return ""
	}
	name := p.Model.Name
	if name == "" {
		return ""
	}
	if p.Model.Provider != "" && !strings.Contains(name, "/") {
		return p.Model.Provider + "/" + name
	}
	return name
}

// applyPigletPreStart applies Piglet defaults needed before model/session setup.
func applyPigletPreStart(p *piglet.Piglet, flags *Args) {
	if p == nil {
		return
	}

	// Apply the piglet's system prompt as the base prompt (like
	// --system-prompt) unless the user passed one explicitly. resolvePiglet
	// inlines a file: reference to Text, so this is path-independent.
	if flags.SystemPrompt == "" && p.SystemPrompt != nil && p.SystemPrompt.Text != "" {
		flags.SystemPrompt = p.SystemPrompt.Text
	}
}

func pigletAmbientSources(p *piglet.Piglet, kind string) *[]string {
	if p == nil {
		return nil
	}
	empty := []string{}
	if p.Discovery == nil {
		return &empty
	}
	if kind == "extensions" {
		return &p.Discovery.Extensions
	}
	return &p.Discovery.Skills
}

// isReadOnlyConfigRootError reports whether err says the config root cannot be written: a read-only file system or a
// permission denial.
func isReadOnlyConfigRootError(err error) bool {
	return errors.Is(err, syscall.EROFS) || errors.Is(err, fs.ErrPermission)
}

// stageExtensionSDKsAtStartup stages the embedded extension SDKs into this build's own directories. A failure warns, because extensions that
// need the SDK then fail to build, except on a config root this user may not write: that is a deployment choice such as a read-only image. This
// build reads only its own staged directories, so nothing another build staged can be used in their place; a Go or Rust build reports the
// missing SDK, and `pig diagnose` reports the SDKs as not staged.
func stageExtensionSDKsAtStartup(ctx context.Context, configRoot string, stderr io.Writer, timeout time.Duration) {
	reportExtensionSDKStageFailure(stderr, stageExtensionSDKsFor(ctx, configRoot, timeout))
}

// stageExtensionSDKsFor stages the embedded extension SDKs, waiting at most timeout for another process's stage lock, and returns the failure a
// caller reports: nil on success and on a config root this user cannot write.
func stageExtensionSDKsFor(ctx context.Context, configRoot string, timeout time.Duration) error {
	stageCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	err := pigsdk.EnsureSyncedContext(stageCtx, configRoot)
	// pig divergence (D157): a config root that cannot be written (EROFS, EACCES, EPERM) is not reported. Pi warns on every start of such a root
	// through its own settings lock (`Invalid settings file ... EACCES`), and the stage is PiG's own addition.
	if isReadOnlyConfigRootError(err) {
		return nil
	}
	return err
}

// reportExtensionSDKStageFailure writes the startup warning for a failed SDK stage; a nil err writes nothing.
func reportExtensionSDKStageFailure(stderr io.Writer, err error) {
	if err == nil {
		return
	}
	_, _ = fmt.Fprintf(stderr, "pig: warning: extension SDK staging failed: %v\n", err)
	_, _ = fmt.Fprintln(stderr, "pig: startup will continue; extensions that need the SDK may fail to build; run 'pig diagnose' for detail")
}

// MainOptions are the options of [Main] (main.ts MainOptions).
type MainOptions struct {
	// ExtensionFactories are the compiled-in extensions an embedding program adds after the built-in ones (main.ts:575). Only the program's own main passes them (docs/specs/extension-factory-trust.md).
	ExtensionFactories []extension.InlineExtension
}

// processCwd is process.cwd(). It is a variable so that a test can make the working directory fail the way Pi's deleted-cwd.test.ts
// stubs process.cwd().
var processCwd = nodepath.Cwd

// startupBenchmarkMode is the part of interactive mode the startup benchmark drives.
type startupBenchmarkMode interface {
	Init(ctx context.Context) error
	Stop(fullscreenExitOutput ...codingagent.FullscreenExitOutput) error
}

// toPromptContextFiles converts codingagent.ContextFile to the shape
// expected by prompts.Options.ContextFiles.
func toPromptContextFiles(cfs []codingagent.ContextFile) []struct{ Path, Content string } {
	out := make([]struct{ Path, Content string }, len(cfs))
	for i, cf := range cfs {
		out[i] = struct{ Path, Content string }{Path: cf.Path, Content: cf.Content}
	}
	return out
}

// resolveCLIResourceFlags resolves local -e, --skill, --prompt-template and
// --theme paths as main.ts:548-550 does: resolvePath(value, cwd) with no trim.
// An invalid file: URL is an error, as fileURLToPath throws and startup fails.
func resolveCLIResourceFlags(flags Args, launchCWD string) (Args, error) {
	resolve := func(paths []string) ([]string, error) {
		out := make([]string, len(paths))
		for i, path := range paths {
			out[i] = path
			if codingagent.IsLocalPath(path) {
				resolved, err := resolvepath.Resolve(path, launchCWD)
				if err != nil {
					return nil, err
				}
				out[i] = resolved
			}
		}
		return out, nil
	}
	var err error
	if flags.Extensions, err = resolve(flags.Extensions); err != nil {
		return flags, err
	}
	if flags.Skills, err = resolve(flags.Skills); err != nil {
		return flags, err
	}
	if flags.PromptTemplates, err = resolve(flags.PromptTemplates); err != nil {
		return flags, err
	}
	if flags.Themes, err = resolve(flags.Themes); err != nil {
		return flags, err
	}
	return flags, nil
}

func resolveSessionDir(flagValue string, sm *codingagent.SettingsManager) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	envName := codingagent.ENV_SESSION_DIR
	if codingagent.UsePiDirs() {
		envName = "PI_CODING_AGENT_SESSION_DIR"
	}
	if envValue := os.Getenv(envName); envValue != "" {
		return codingagent.ExpandTildePath(envValue), nil
	}
	if sm != nil {
		return sm.GetSessionDir()
	}
	return "", nil
}

func newSessionManagerWithDir(cwd, sessionDir string) *codingagent.SessionManager {
	if sessionDir != "" {
		return codingagent.NewSessionManagerWithDir(cwd, sessionDir)
	}
	return codingagent.NewSessionManager(cwd)
}

// isValidSessionID validates session ID format.
// Mirrors upstream assertValidSessionId (session-manager.ts).
var validSessionIDPattern = lazyregexp.New(`^[A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?$`)

func isValidSessionID(id string) bool {
	return validSessionIDPattern.MatchString(id)
}

// truthyEnvFlag mirrors upstream main.ts isTruthyEnvFlag: "1", "true" or
// "yes", case-insensitively.
func truthyEnvFlag(value string) bool {
	lower := strings.ToLower(value)
	return value == "1" || lower == "true" || lower == "yes"
}

// noModelFallbackMessage is the message interactive mode shows through its option: the login guidance of a runtime without any model. A fallback to another model is a diagnostic of the runtime, so it is not shown twice (main.ts:1023-1024).
func noModelFallbackMessage(session *coding.Session, message string) string {
	if session.Model() != nil {
		return ""
	}
	return message
}
