package cli

import (
	"testing"
)

func TestParseArgsNoStdin(t *testing.T) {
	if f := parseArgs([]string{"--no-stdin", "-p", "hi"}); !f.NoStdin || len(f.Diagnostics) != 0 || len(f.Messages) != 1 {
		t.Fatalf("parseArgs(--no-stdin -p hi) = %+v", f)
	}
	if f := parseArgs([]string{"-p", "hi"}); f.NoStdin {
		t.Fatal("NoStdin must default to false")
	}
}
