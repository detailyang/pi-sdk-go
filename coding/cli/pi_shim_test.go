package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/fspublish"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

func TestPiShimArguments(t *testing.T) {
	flags := parseArgs([]string{"--zeta=1", "--pi-shim", "pig", "--alpha", "--pi-shim=pi", "--model", "--pi-shim=off", "--", "--pi-shim=pig"})
	if flags.piShim != "pi" || flags.Model != "--pi-shim=off" || !slices.Equal(flags.Messages, []string{"--pi-shim=pig"}) || len(flags.Diagnostics) != 0 {
		t.Fatalf("flag, other option's value or prompt misparsed: %+v", flags)
	}
	if got := flags.extensionFlagValues(); len(got) != 2 || got[0].Name != "zeta" || got[1].Name != "alpha" {
		t.Fatalf("extension flags = %+v", got)
	}
	for _, arg := range []string{"--pi-shim", "--pi-shim=", "--pi-shim=bad"} {
		got := parseArgs([]string{arg, "--print"})
		if !got.Print || len(got.Diagnostics) != 1 || got.Diagnostics[0].Type != "error" || !strings.Contains(got.Diagnostics[0].Message, "--pi-shim") {
			t.Errorf("%s: print=%t diagnostics=%+v", arg, got.Print, got.Diagnostics)
		}
	}
}

func piTestExecutable(t *testing.T) string {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return binary
}

func piTestBin(t *testing.T, target string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "command directory")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	name := testExecutable(filepath.Join(dir, "pi"))
	if runtime.GOOS == "windows" {
		if err := fspublish.LinkOrCopy(target, name); err != nil {
			t.Fatal(err)
		}
	} else {
		testenv.Symlink(t, target, name)
	}
	return dir
}
