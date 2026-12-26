package cli

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// upstream: packages/coding-agent/src/core/settings-manager.ts:99-113
func TestPackageAutoloadJSONPresence(t *testing.T) {
	t.Parallel()
	for _, input := range []string{`"npm:pi-tools"`, `{"source":"npm:pi-tools"}`, `{"source":"npm:pi-tools","autoload":false}`, `{"source":"npm:pi-tools","autoload":true}`} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			var pkg codingagent.PackageSource
			require.NoError(t, json.Unmarshal([]byte(input), &pkg))
			encoded, err := json.Marshal(pkg)
			require.NoError(t, err)
			assert.JSONEq(t, input, string(encoded))
		})
	}
}
