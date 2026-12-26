package cli

// pig additive (D41): Pig adds namespaced, side-effect-free Package inventory
// and validation without changing upstream Package installation or settings.

type packageValidationOutput struct {
	Valid     bool           `json:"valid"`
	Root      string         `json:"root"`
	Resources map[string]int `json:"resources,omitempty"`
	Error     string         `json:"error,omitempty"`
}

type packageOperationOutput struct {
	Command string `json:"command"`
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

type packageListOutput struct {
	Packages []packageListItem `json:"packages"`
}

type packageListItem struct {
	Source        string `json:"source"`
	Scope         string `json:"scope"`
	InstalledPath string `json:"installedPath,omitempty"`
	Filtered      bool   `json:"filtered"`
}
