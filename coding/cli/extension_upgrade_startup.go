package cli

import (
	"io"
)

// pig additive (D109): see extension_upgrade_command.go.

// startupUpgradeOptions selects how startup answers extensions written for an older SDK.
type startupUpgradeOptions struct {
	// Interactive asks the user; otherwise only Auto upgrades.
	Interactive bool
	// Auto upgrades without asking: the extensionsAutoUpgrade setting.
	Auto     bool
	Upgrader *extensionUpgrader
	In       io.Reader
	Out      io.Writer
}
