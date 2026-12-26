//go:build linux

package cli

// rpcSignalChildrenHelperEnv names the signal the helper process sends to its RPC child.
const rpcSignalChildrenHelperEnv = "PIG_TEST_RPC_SIGNAL_CHILDREN"
