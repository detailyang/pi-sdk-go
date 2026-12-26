//go:build !pig_strip_mcp

package cli

// Pi's main.ts routes `mcp` after the package and config commands and before argument parsing, and hands the rest of the arguments and the process exit code to runMcpCommand (.upstream/v0.99.1/packages/coding-agent/src/main.ts:608-612).

type mcpCLIRun struct {
	stdout, stderr string
	exitCode       int
}
