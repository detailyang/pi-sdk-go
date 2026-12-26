package cli

// configuredPackagesReport is the JSON of `pig install --validate-only --json` with no source: whether every configured local Package resolves.
// Checked counts the local entries of the user and trusted project settings; Missing lists each one that does not resolve to a directory.
type configuredPackagesReport struct {
	Valid   bool                       `json:"valid"`
	Checked int                        `json:"checked"`
	Missing []missingConfiguredPackage `json:"missing"`
}

type missingConfiguredPackage struct {
	Source string `json:"source"`
	Scope  string `json:"scope"`
	// Path is the directory the source resolved to; omitted when the source did not resolve to a path.
	Path   string `json:"path,omitempty"`
	Error  string `json:"error"`
	Remove string `json:"remove"`
}
