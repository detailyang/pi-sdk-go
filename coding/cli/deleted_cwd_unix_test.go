//go:build !windows

package cli

const deletedCwdChildEnv = "PIG_TEST_DELETED_CWD_CHILD"

// deletedCwdMessage is the line Pi's main() prints when process.cwd() throws ENOENT (main.ts, 88ffcdc7, #11511).
const deletedCwdMessage = "Error: The current working directory no longer exists. Change to an existing directory and try again."

const cwdErrorChildEnv = "PIG_TEST_CWD_ERROR_CHILD"
