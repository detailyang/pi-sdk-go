package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigsdklock"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// stagedSDKDir returns the per-build directory this binary stages the lang SDK into under root.
func stagedSDKDir(t *testing.T, root, lang string) string {
	t.Helper()
	dir, err := pigsdklock.StagedSDKDir(root, lang)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// sdkLanguageStripped reports whether this build strips the SDK of a scaffold language, so the loops over the languages leave it out: a
// scaffold of that language is built from the staged SDK, which a build with the strip tag does not carry.
func sdkLanguageStripped(language string) bool {
	return pigstrip.Has(pigstrip.ListFeatures, "extension-sdk-"+language)
}

func assertScaffoldHasNoYAML(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && (strings.HasSuffix(entry.Name(), ".yaml") || strings.HasSuffix(entry.Name(), ".yml")) {
			t.Errorf("scaffold emitted YAML file %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
