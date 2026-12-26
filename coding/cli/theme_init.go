package cli

import (
	"github.com/Pi-in-Go/PiG/tui"
)

// themeWatcher is the process-wide theme watcher theme.ts keeps in a module variable (startThemeWatcher). initTheme replaces it.
var themeWatcher *tui.ThemeWatcher
