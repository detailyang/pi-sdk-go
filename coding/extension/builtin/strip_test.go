package builtin_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension/builtin"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

const pigModule = "github.com/Pi-in-Go/PiG"

// goListDeps runs `go list [-tags tags] -deps pkg` and returns the listed packages.
func goListDeps(t *testing.T, tags, pkg string) []string {
	t.Helper()
	return goList(t, tags, "-deps", pkg)
}

func goList(t *testing.T, tags string, args ...string) []string {
	t.Helper()
	if testing.Short() {
		t.Skip("go list of cmd/pig in -short mode")
	}
	cmd := []string{"list"}
	if tags != "" {
		cmd = append(cmd, "-tags", tags)
	}
	out, err := exec.Command("go", append(cmd, args...)...).Output()
	if err != nil {
		t.Fatalf("go %s: %v", strings.Join(append(cmd, args...), " "), err)
	}
	return strings.Fields(string(out))
}

// linksPackage reports whether pkg or one of its subpackages is in the list.
func linksPackage(list []string, pkg string) bool {
	return slices.ContainsFunc(list, func(listed string) bool { return listed == pkg || strings.HasPrefix(listed, pkg+"/") })
}

// A built-in a Piglet strips at runtime has no registry row, as in a Binary that compiled it out; the others keep their
// order. Unstripped, the registry is the stock list.
func TestRuntimeStripDropsBuiltinRows(t *testing.T) {
	stock := entryNamesOf(builtin.All(builtin.Options{}))
	for _, name := range []string{"codemode", "tool-search", "mcp", "pig-login"} {
		if pigstrip.Has(pigstrip.ListExtensions, name) {
			continue // compiled out of this test binary: its OFF shim recorded the strip
		}
		if !slices.Contains(stock, name) {
			t.Fatalf("stock registry %v lacks %s", stock, name)
		}
		t.Run(name, func(t *testing.T) {
			t.Cleanup(pigstrip.Strip(pigstrip.ListExtensions, name))
			got := entryNamesOf(builtin.All(builtin.Options{}))
			if want := slices.DeleteFunc(slices.Clone(stock), func(n string) bool { return n == name }); !slices.Equal(got, want) {
				t.Errorf("registry = %v, want %v", got, want)
			}
		})
	}
	if got := entryNamesOf(builtin.All(builtin.Options{})); !slices.Equal(got, stock) {
		t.Errorf("registry after undo = %v, want %v", got, stock)
	}
}

func entryNamesOf(entries []builtin.Extension) []string {
	var out []string
	for _, entry := range entries {
		out = append(out, entry.Name)
	}
	return out
}
