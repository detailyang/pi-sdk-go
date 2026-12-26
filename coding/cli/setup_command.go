package cli

import (
	_ "github.com/Pi-in-Go/PiG/internal/tlsdistrust" // hardens http.DefaultTransport, which pig setup downloads use (pig additive (D191))
)

const setupUsage = `Usage: pig setup [status|go|container]

  status      Show the toolchains PiG uses for extensions and Piglet builds (default)
  go          Install a verified Go toolchain under $PIG_HOME/toolchains/go
              --version goX.Y.Z   Go release to install (default: this binary's Go)
  container   Show how to install a container runtime on this system
`

type setupTool struct {
	name, purpose, remedy string
	find                  func() (string, bool)
	// problem, when set, reports a found tool that cannot do its job: the next
	// step for it, or "" when it works.
	problem func() string
}
