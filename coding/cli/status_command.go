package cli

// pig additive (D41): Pig adds a side-effect-free aggregate status surface.

import (
	"path/filepath"

	"github.com/Pi-in-Go/PiG/internal/lazyregexp"
	"github.com/Pi-in-Go/PiG/tui"
)

type statusOutput struct {
	Healthy      bool                `json:"healthy"`
	Paths        statusPaths         `json:"paths"`
	Trust        projectTrustReport  `json:"trust"`
	ActivePiglet *statusActivePiglet `json:"activePiglet,omitempty"`
	Packages     statusPackages      `json:"packages"`
	Resources    statusResources     `json:"resources"`
	Piglets      statusPiglets       `json:"piglets"`
	Errors       []string            `json:"errors"`
	Warnings     []string            `json:"warnings"`
}

type statusPaths struct {
	Home    string `json:"home"`
	Agent   string `json:"agent"`
	Project string `json:"project"`
}

type statusPackages struct {
	Total   int `json:"total"`
	User    int `json:"user"`
	Project int `json:"project"`
}

type statusResources struct {
	Total    int                  `json:"total"`
	Enabled  int                  `json:"enabled"`
	Disabled int                  `json:"disabled"`
	Ignored  int                  `json:"ignored"`
	ByKind   map[string]int       `json:"byKind"`
	Items    []statusResourceItem `json:"items"`
}

type statusResourceItem struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Scope   string `json:"scope"`
	Origin  string `json:"origin"`
	Source  string `json:"source"`
	Enabled bool   `json:"enabled"`
	// Ignored is why this run does not load the resource although it exists: "untrusted" (its project is not trusted) or
	// "piglet-discovery" (the active Piglet's discovery excludes its scope). Empty when it applies. An ignored resource is never enabled.
	Ignored string `json:"ignored,omitempty"`
	Health  string `json:"health"`
}

type statusPiglets struct {
	Total      int `json:"total"`
	WithSource int `json:"withSource"`
	WithBinary int `json:"withBinary"`
}

// statusActivePiglet is the Piglet the session that started this command runs, read from PIG_ACTIVE_PIGLET_SOURCE (or this
// process's own Piglet Binary). Its discovery marks ambient extensions and skills as ignored.
type statusActivePiglet struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Binary bool   `json:"binary"`
}

// statusResourceEntry is one inventory item with the reason this run ignores it, empty when it applies.
type statusResourceEntry struct {
	tui.ResourceItem
	ignored string
}

// Reasons status gives for a resource the run does not load.
const (
	statusIgnoredUntrusted = "untrusted"
	statusIgnoredPiglet    = "piglet-discovery"
)

// statusURL finds the URLs in a message: a scheme, "://", and everything up to a space or an unescaped double quote, which a %q-quoted
// source ends with. A single quote is part of the URL: user information may hold one.
var statusURL = lazyregexp.New(`[A-Za-z][A-Za-z0-9+.-]*://(?:\\.|[^\s"<>])+`)

// jsonSnippet is what JSON.parse quotes after an unexpected token: about twenty characters of the file around the error.
var jsonSnippet = lazyregexp.New(`(?s)^(.*Unexpected token '.'), .* is not valid JSON$`)

// canonicalStatusPath is path made absolute with the symbolic links of its existing part resolved. The part that does not exist yet is
// kept as written, so the answer for a directory does not change when something creates it: on macOS a temporary directory is
// /var/... but /private/var/... once resolved, and a report that names the agent directory before the first run created it must name it
// as the second run does.
func canonicalStatusPath(path string) string {
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	return filepath.Clean(resolveExistingPrefix(path))
}

// resolveExistingPrefix resolves the symbolic links of the longest existing leading part of the absolute path and appends the rest.
func resolveExistingPrefix(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return resolved
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(resolveExistingPrefix(parent), filepath.Base(path))
}
