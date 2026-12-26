package cli

import (
	"os"
	"time"

	"golang.org/x/term"

	"github.com/Pi-in-Go/PiG/coding/extension"
)

// extensionLoginPreviewTimeout bounds building, loading, and rendering the
// previewed extension. Tests replace it with their wait budget because a cold
// extension build on a loaded machine can take longer.
var extensionLoginPreviewTimeout = 30 * time.Second

var extensionLoginPreviewWidth = func() int {
	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width <= 0 {
		return 80
	}
	return width
}

// pig additive (D60): preview the typed native login without starting a
// model session or restoring the retired authored extension manifest.
type loginPreviewUI struct {
	extension.UIContext
	definition extension.ValidatedLoginDefinition
	accepted   bool
}
