//go:build linux

package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Issue #588: a native-SDK pass-through custom editor (bareEditor{ *sdk.Editor })
// installed via ctx.SetEditorComponent must keep the slash-command autocomplete
// dropdown when typing "/" and complete "/h" + Tab to "/hotkeys", both with and
// without an extension autocomplete provider wrapper and across /reload.
const goDelegatedEditorReproSource = `package editor_dropdown_repro

import (
	"os"

	sdk "github.com/Pi-in-Go/PiG/extensions/sdk"
)

type bareEditor struct{ *sdk.Editor }

func (b *bareEditor) Render(width int) ([]string, error) {
	lines, err := b.Editor.Render(width)
	if err != nil {
		return nil, err
	}
	return append(lines, "DELEGATED-MARKER-588"), nil
}

func Extension() *sdk.Extension {
	ext := sdk.New("editor-dropdown-repro")
	ext.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		if os.Getenv("ISSUE588_WRAP_AUTOCOMPLETE") == "1" {
			if err := ctx.AddAutocompleteProvider(func(_ sdk.Context, base *sdk.AutocompleteProvider) (*sdk.AutocompleteProvider, error) {
				return base, nil
			}); err != nil {
				return nil, err
			}
		}
		return nil, ctx.SetEditorComponent(func(base *sdk.Editor) sdk.EditorComponent {
			return &bareEditor{base}
		})
	})
	return ext
}
`

func writeDelegatedEditorReproExtension(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "editor-dropdown-repro")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	goMod := "module example.com/editor-dropdown-repro\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.0.0\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extension.go"), []byte(goDelegatedEditorReproSource), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}
