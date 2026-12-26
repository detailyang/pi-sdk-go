package cli

import (
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// Pi main.ts:368-382 passes the requested fork ID into SessionManager.forkFrom and writes the fork, not the source.
func TestStartupForkPreservesRequestedID(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source.jsonl")
	startupNameSessionFixture(t, root, source)
	selection, err := resolveStartupSessionSelection(Args{Fork: source, SessionID: "chosen-fork-id"}, root, root)
	if err != nil {
		t.Fatal(err)
	}
	header, err := codingagent.ReadSessionHeader(selection.forkPath)
	if err != nil || header == nil || header.ID != "chosen-fork-id" {
		t.Fatalf("fork header = %+v, %v", header, err)
	}
	if selection.forkPath == source {
		t.Fatal("fork replaced source")
	}
	original, err := codingagent.ReadSessionHeader(source)
	if err != nil || original == nil || original.ID != "existing-session" {
		t.Fatalf("source header = %+v, %v", original, err)
	}
}
