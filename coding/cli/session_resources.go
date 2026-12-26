package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/Pi-in-Go/PiG/internal/jsstring"
	"github.com/Pi-in-Go/PiG/internal/lazyregexp"

	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/coding/extension"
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
)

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
