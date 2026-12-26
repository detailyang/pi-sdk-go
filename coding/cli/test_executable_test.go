package cli

import (
	"runtime"
)

// testExecutable returns path as a name the platform can start: Windows runs
// only files with an executable extension.
func testExecutable(path string) string {
	if runtime.GOOS == "windows" {
		return path + ".exe"
	}
	return path
}
