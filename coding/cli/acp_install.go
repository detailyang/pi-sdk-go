package cli

import (
	"path/filepath"
)

const acpPackageSource = "npm:@pi-in-go/pigpen-acp"

// acpSourceRel is where the Package ships the pig-acp source, relative to its root.
var acpSourceRel = filepath.Join("extensions", "acp", "cmd", "pig-acp")
