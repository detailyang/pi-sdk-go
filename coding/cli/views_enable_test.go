package cli

import (
	"encoding/json"

	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
)

// viewsEntryEnv names the entry of the pig command the test binary runs as a fresh process (see TestPigEntriesEnableExtensionViews).
const viewsEntryEnv = "PIG_TEST_VIEWS_ENTRY"

// buildExtensionViews builds a view that holds an editor, a grid and an input, as the host does for a view an extension
// mounts. It fails with the sentence that names the call in a process that did not enable them.
func buildExtensionViews() error {
	surface := subprocess.NewMountSurface(subprocess.MountSurfaceOptions{Repaint: func() {}, Activate: func(subprocess.MountActivation) {}, Leave: func() {}})
	return surface.Accept(json.RawMessage(`{"root":{"kind":"vstack","children":[{"kind":"grid","id":"g","columns":1,"cells":[{"value":"a","label":"1"}]},{"kind":"input","id":"i"},{"kind":"editor","id":"e"}]}}`), "")
}
