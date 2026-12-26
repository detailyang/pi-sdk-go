package cli

import (
	"time"
)

// extensionValidationReport is the JSON contract emitted by `pig install
// --validate-only --json`.
//
// pig additive (D28): downstream-only extension validation report surface;
// upstream pi has no validate-only install mode or machine-readable extension
// validation output. External controllers can consume it to gate publication.
type extensionValidationReport struct {
	Valid     bool     `json:"valid"`
	Name      string   `json:"name"`
	Source    string   `json:"source,omitempty"`
	Path      string   `json:"path,omitempty"`
	Hash      string   `json:"hash,omitempty"`
	Tools     []string `json:"tools,omitempty"`
	Commands  []string `json:"commands,omitempty"`
	Handlers  []string `json:"handlers,omitempty"`
	Flags     []string `json:"flags,omitempty"`
	Shortcuts []string `json:"shortcuts,omitempty"`
	Providers []string `json:"providers,omitempty"`
	// ToolDetails and CommandDetails carry the model- and user-facing text of
	// each registered surface (descriptions, prompt snippets, guidelines) so a
	// downstream validator can scan it for prompt injection. The flat name
	// lists above stay authoritative for counts and duplicate detection.
	ToolDetails    []toolDetailReport               `json:"toolDetails,omitempty"`
	CommandDetails []commandDetailReport            `json:"commandDetails,omitempty"`
	Registered     bool                             `json:"registered"`
	Definition     *extensionValidationSourceReport `json:"definition,omitempty"`
	Phase          string                           `json:"phase,omitempty"`
	Code           string                           `json:"code,omitempty"`
	StderrLog      string                           `json:"stderrLog,omitempty"`
	Warnings       []string                         `json:"warnings,omitempty"`
	// AutoDiscovered says whether auto-discovery, as Pi does it, would load this extension from an extensions directory. A source
	// that it does not find there still loads by an explicit path (-e, a settings entry), so Valid does not depend on it. Only a
	// valid report has it.
	AutoDiscovered *bool  `json:"autoDiscovered,omitempty"`
	Error          string `json:"error,omitempty"`
}

// toolDetailReport is the scannable text surface of one registered tool.
type toolDetailReport struct {
	Name             string   `json:"name"`
	Label            string   `json:"label,omitempty"`
	Description      string   `json:"description,omitempty"`
	PromptSnippet    string   `json:"promptSnippet,omitempty"`
	PromptGuidelines []string `json:"promptGuidelines,omitempty"`
}

// commandDetailReport is the scannable text surface of one registered command.
type commandDetailReport struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type extensionValidationSourceReport struct {
	Form       string `json:"form"`
	Language   string `json:"language"`
	Root       string `json:"root"`
	Entrypoint string `json:"entrypoint,omitempty"`
	Package    string `json:"package,omitempty"`
	Factory    string `json:"factory,omitempty"`
	Packable   bool   `json:"packable"`
	Runtime    string `json:"runtime"`
	SDK        string `json:"sdk,omitempty"`
	Isolation  string `json:"isolation"`
}

type extensionValidationSetReport struct {
	Valid       bool                             `json:"valid"`
	Extensions  []extensionValidationReport      `json:"extensions"`
	Diagnostics []extensionValidationDiagnostic  `json:"diagnostics,omitempty"`
	Placement   extensionValidationPlacementPlan `json:"placement"`
}

type extensionValidationDiagnostic struct {
	Severity   string   `json:"severity"`
	Code       string   `json:"code"`
	Message    string   `json:"message"`
	Kind       string   `json:"kind,omitempty"`
	Name       string   `json:"name,omitempty"`
	Extensions []string `json:"extensions,omitempty"`
}

type extensionValidationPlacementPlan struct {
	Policy string                              `json:"policy"`
	Groups []extensionValidationPlacementGroup `json:"groups,omitempty"`
	Cells  []extensionValidationPlacementCell  `json:"cells,omitempty"`
}

type extensionValidationPlacementGroup struct {
	ID         string   `json:"id"`
	Key        string   `json:"key"`
	Hash       string   `json:"hash,omitempty"`
	Language   string   `json:"language,omitempty"`
	Runtime    string   `json:"runtime,omitempty"`
	SDK        string   `json:"sdk,omitempty"`
	Isolation  string   `json:"isolation,omitempty"`
	Extensions []string `json:"extensions"`
	Strategy   string   `json:"strategy"`
	Status     string   `json:"status"`
}

type extensionValidationPlacementCell struct {
	ID         string   `json:"id"`
	GroupID    string   `json:"groupId,omitempty"`
	Key        string   `json:"key,omitempty"`
	Hash       string   `json:"hash,omitempty"`
	Language   string   `json:"language,omitempty"`
	Runtime    string   `json:"runtime,omitempty"`
	SDK        string   `json:"sdk,omitempty"`
	Isolation  string   `json:"isolation,omitempty"`
	Extensions []string `json:"extensions"`
	Action     string   `json:"action"`
	Status     string   `json:"status"`
}

// validationLoadTimeout is the time validation allows to start and register an
// extension once it is built.
const validationLoadTimeout = 2 * time.Minute

type placementMetadata struct {
	language   string
	runtime    string
	sdk        string
	isolation  string
	entrypoint string
}
