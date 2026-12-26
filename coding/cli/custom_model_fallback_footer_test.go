//go:build linux

package cli

import (
	"regexp"
)

// customModelFooterControl matches the control sequences of a painted frame, so the footer row reads as the text a terminal shows.
var customModelFooterControl = regexp.MustCompile("\x1b\\[[0-9;:?<>=]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|\x1b[78=>]")

// customModelFooterRow is the end of the footer's stats row of the model nosuch: the context window after the share of it in use, the
// auto-compaction mark, the padding, then the model, with its provider in front when more than one provider is available.
var customModelFooterRow = regexp.MustCompile(`%/([0-9.]+[kM]?)(?: \(auto\))? +(?:\(configured\) )?nosuch`)
