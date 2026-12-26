package cli

const (
	piShimModeEnv = "PIG_PI_SHIM"
	piShimDirEnv  = "PIG_PI_SHIM_DIR"
	piShimExeEnv  = "PIG_PI_SHIM_EXE"
	piShimPrefix  = "pig-pi-"
)

func validPiShimMode(mode string) bool {
	return mode == "pig" || mode == "pi" || mode == "off"
}
