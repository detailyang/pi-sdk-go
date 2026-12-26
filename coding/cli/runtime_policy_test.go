package cli

// runtimePolicyChildEnv makes the test binary run the command line as a child: "1" runs Main(--version) and prints, as it exits, the
// GOMAXPROCS it started with, the GOMAXPROCS it exits with and its GC percent; "rpc" runs Main(--mode rpc).
const runtimePolicyChildEnv = "PIG_TEST_RUNTIME_POLICY_CHILD"
