package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

func writeStatusSkillPackage(t *testing.T, root string) {
	t.Helper()
	writeResourceFixture(t, filepath.Join(root, "package.json"), `{"name":"pkg","pi":{"skills":["skills"]}}`)
	for _, name := range []string{"alpha", "beta"} {
		writeResourceFixture(t, filepath.Join(root, "skills", name, "SKILL.md"), "---\nname: "+name+"\ndescription: d\n---\n")
	}
}

func writeResourceFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeStatusExtensionPackage writes a Package whose only extension is
// src/index.ts, the layout pi-fff, pi-subagents and pi-subdir-context share.
func writeStatusExtensionPackage(t *testing.T, root, name string) {
	t.Helper()
	writeResourceFixture(t, filepath.Join(root, "package.json"), `{"name":"`+name+`","pi":{"extensions":["./src/index.ts"]}}`)
	writeResourceFixture(t, filepath.Join(root, "src", "index.ts"), "export default function (pi) {}\n")
}

// A path through a symbolic link names the same directory whether or not the part below the link exists yet, so the report does not
// change when a run creates the agent directory (on macOS the temporary directory is a link: /var -> /private/var).
func TestCanonicalStatusPathResolvesTheExistingPartOfAMissingPath(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	link := filepath.Join(root, "link")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	testenv.RequireDirectoryLink(t, real, link)
	canonicalReal := canonicalStatusPath(real)
	missing := filepath.Join(link, "agent", ".pig")
	if got, want := canonicalStatusPath(missing), filepath.Join(canonicalReal, "agent", ".pig"); got != want {
		t.Errorf("missing path = %q, want %q", got, want)
	}
	if err := os.MkdirAll(filepath.Join(real, "agent", ".pig"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, want := canonicalStatusPath(missing), filepath.Join(canonicalReal, "agent", ".pig"); got != want {
		t.Errorf("created path = %q, want %q", got, want)
	}
}
