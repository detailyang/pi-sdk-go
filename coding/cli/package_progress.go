package cli

import (
	"fmt"
	"io"

	"github.com/Pi-in-Go/PiG/internal/packagemanager"
)

// Ports packages/coding-agent/src/core/package-manager.ts (ProgressEvent, ProgressCallback, withProgress).

// Package CLI output prints starts; the command caller owns success and failure diagnostics.
func packageProgressPrinter(writer io.Writer) packagemanager.ProgressCallback {
	return func(event packagemanager.ProgressEvent) {
		switch {
		case event.Type == "start" && event.Message != nil:
			// upstream: package-manager-cli.ts progress callback process.stdout.write(chalk.dim(`${event.message}\n`)).
			_, _ = fmt.Fprint(writer, chalkDim(*event.Message+"\n"))
		case event.Type == "progress" && event.Message != nil && *event.Message != "":
			// upstream (0d23d534): `else if (event.type === "progress" && event.message)` prints chalk.yellow(`${event.message}\n`).
			_, _ = fmt.Fprint(writer, chalkYellow(*event.Message+"\n"))
		}
	}
}

// updateSummary collects what `pig update` reports about the packages it updated: the changed packages from "result" events and the
// number of warnings the update printed (package-manager-cli.ts updatedPackages, warningCount).
type updateSummary struct {
	updated      []string
	warningCount int
}
