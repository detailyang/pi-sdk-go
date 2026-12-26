package cli

import (
	"github.com/Pi-in-Go/PiG/coding/piglet"
	"github.com/Pi-in-Go/PiG/coding/pigletbuild/binarypiglet"
)

// inspectedPiglet is the Piglet a status or diagnose run reports on: the session's Piglet that the environment names, or this
// process's baked Piglet when it is a Piglet Binary.
type inspectedPiglet struct {
	// Source is the Piglet file path, or the Piglet Binary's name.
	Source string
	Name   string
	// Baked marks a Piglet Binary's Piglet.
	Baked bool
	// Open marks a Piglet Binary that accepts overlays (D202), whose Piglet discovery applies as for a Piglet file. The
	// discovery of any other Binary excludes every ambient extension and skill.
	Open bool
	// Piglet is nil when a Binary's Piglet is not this process's own or when the source could not load; Err says why.
	Piglet *piglet.Piglet
	Err    error
}

func init() {
	piglet.SetRunningBinary(func() (string, bool, bool) {
		return binarypiglet.Name(), binarypiglet.Closed(), binarypiglet.IsPigletBinary()
	})
}
