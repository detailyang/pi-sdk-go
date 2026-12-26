package cli

import (
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// skillLoadResult keeps the input paths for subsequent resource reloads.
type skillLoadResult struct {
	// Defs are the fully-loaded skill definitions, ready for the system prompt
	// and /skill: command registration.
	Defs []*codingagent.SkillDef
	// Paths are the source paths from which Defs were loaded (for the
	// SkillPaths interactive-mode option and hot-reload).
	Paths       []string
	Diagnostics []extension.ResourceDiagnostic
}

func resolveAndLoadSkills(paths []string) (*skillLoadResult, error) {
	defs, diagnostics, err := loadSkills(paths, false)
	return &skillLoadResult{Defs: defs, Paths: paths, Diagnostics: diagnostics}, err
}
