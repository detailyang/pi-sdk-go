package cli

import (
	"os"
)

type extensionInitOptions struct {
	path          string
	name          string
	lang          string
	login         bool
	force         bool
	isolated      bool
	jsonOutput    bool
	help          bool
	invalidOption string
}

type extensionInitReport struct {
	Created  bool     `json:"created"`
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	Language string   `json:"language"`
	SDKPath  string   `json:"sdkPath"`
	Files    []string `json:"files,omitempty"`
	Error    string   `json:"error,omitempty"`
}

type scaffoldFile struct {
	rel  string
	body string
	mode os.FileMode
}

var initLanguages = []string{"go", "python", "rust", "lisp", "node"}

// ── Go templates ─────────────────────────────────────────────────────────────

// ── Python templates ─────────────────────────────────────────────────────────

// ── Lisp templates ───────────────────────────────────────────────────────────

// ── Node templates ───────────────────────────────────────────────────────────

// ── Rust templates ───────────────────────────────────────────────────────────
