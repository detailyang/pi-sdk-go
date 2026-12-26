package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

func previewDefinition() extension.LoginDefinition {
	rows := func(w, h int) []string {
		r := make([]string, h)
		for i := range r {
			r[i] = strings.Repeat(".", w)
		}
		return r
	}
	d := extension.LoginDefinition{Brand: rows(41, 5), Hero: rows(32, 14), Mascot: rows(16, 14), Palette: map[string]string{"X": "#112233"}, Name: "Preview", Description: "Production renderer", Tagline: "No model and no session"}
	d.Brand[0] = "X" + d.Brand[0][1:]
	return d
}

// useLoginPreviewTestBudget bounds preview-login by the test wait budget: each
// test builds the fixture extension into a fresh PIG_HOME, which can exceed
// the 30 s product bound on a loaded machine.
func useLoginPreviewTestBudget(t *testing.T) {
	t.Helper()
	old := extensionLoginPreviewTimeout
	extensionLoginPreviewTimeout = testbudget.Wait(t)
	t.Cleanup(func() { extensionLoginPreviewTimeout = old })
}

func sessionFiles(t *testing.T, root string) string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".jsonl") {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			paths = append(paths, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(paths, "\n")
}
