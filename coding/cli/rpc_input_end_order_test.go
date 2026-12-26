package cli

import (
	"testing"
)

type rpcOrderImplementation = struct {
	name  string
	start func(t *testing.T, extraEnv ...string) (*rpcProcess, string)
}
