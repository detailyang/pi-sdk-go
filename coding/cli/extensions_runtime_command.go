package cli

import (
	"github.com/Pi-in-Go/PiG/coding/extension/host/tsruntime"
)

// extensionsRuntimeStatus is the JSON shape of `pig extensions runtime status --json`.
type extensionsRuntimeStatus struct {
	Request   tsruntime.Request     `json:"request"`
	Platform  string                `json:"platform"`
	Root      string                `json:"root"`
	Selection tsruntime.Selection   `json:"selection"`
	Installed []tsruntime.Installed `json:"installed"`
	// NodeOnly lists the extension sets that failed to start on a slot runtime and started on Node: they run on Node until a file of the set changes.
	//portlint:allow emptydrop PiG-only `pig extensions runtime status --json` (pig additive (D19), no Pi counterpart); an absent nodeOnly means no set runs on Node only
	NodeOnly []tsruntime.NodeOnlyEntry `json:"nodeOnly,omitempty"`
}
