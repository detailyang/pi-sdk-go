package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Pi-in-Go/PiG/internal/coding/pigversion"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// cliInventoryRow is one entry of test/parity/interfaces/cli-v<pinned version>.json, the compiler-derived list of the pinned Pi's
// command-line flags.
type cliInventoryRow struct {
	ID      string   `json:"id"`
	Command string   `json:"command"`
	Flag    string   `json:"flag"`
	Aliases []string `json:"aliases"`
	Value   string   `json:"value"`
}

func loadCLIInventory(t *testing.T) []cliInventoryRow {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "test", "parity", "interfaces", "cli-v"+pigversion.UpstreamVersion+".json"))
	require.NoError(t, err)
	var doc struct {
		Interfaces []cliInventoryRow `json:"interfaces"`
	}
	require.NoError(t, json.Unmarshal(data, &doc))
	return doc.Interfaces
}

// spellings is the flag followed by its aliases: the forms a Pi user can type.
func (r cliInventoryRow) spellings() []string { return append([]string{r.Flag}, r.Aliases...) }

// argsFor is the command line that gives the flag its value, as args.ts reads it.
func (r cliInventoryRow) argsFor(spelling string) []string {
	if r.Value == "" {
		return []string{spelling}
	}
	return []string{spelling, "value"}
}

// strippedHelpFlag names the strip ID whose removal drops the help entry of a Pi flag: --export is HTML export, --no-mcp the MCP
// built-in extension.
func strippedHelpFlag(flag string) (list, id string, ok bool) {
	switch flag {
	case "--export":
		return pigstrip.ListFeatures, pigstrip.ExportHTML, true
	case "--no-mcp":
		return pigstrip.ListExtensions, "mcp", true
	}
	return "", "", false
}

// helpLine is the line of text that starts the entry for flag.
func helpLine(text, flag string) string {
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == flag || strings.HasPrefix(trimmed, flag+" ") || strings.HasPrefix(trimmed, flag+",") {
			return line
		}
	}
	return ""
}
