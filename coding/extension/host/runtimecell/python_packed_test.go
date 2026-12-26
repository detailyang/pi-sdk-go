package runtimecell_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func writePythonFactoryModule(t *testing.T, moduleName, extName, toolName string) string {
	t.Helper()
	dir := t.TempDir()
	src := fmt.Sprintf(`import pig_sdk


def new_extension():
    ext = pig_sdk.Extension(%q)
    ext.tool(%q, "test tool", {"type": "object"}, lambda ctx, params: {"content": "ok"})
    return ext
`, extName, toolName)
	if err := os.WriteFile(filepath.Join(dir, moduleName+".py"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}
