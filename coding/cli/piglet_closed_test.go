package cli

import (
	"strings"
	"testing"
)

const (
	closedPigletYAML = "name: pig-tern\nbuild:\n  closed: true\n"
	openPigletYAML   = "name: pig-tern\n"
)

func wantClosedRefusal(t *testing.T, got, what string) {
	t.Helper()
	for _, want := range []string{"Piglet Binary (pig-tern)", "build.closed: true", what} {
		if !strings.Contains(got, want) {
			t.Fatalf("refusal %q lacks %q", got, want)
		}
	}
}

func TestClosedPigletBinaryRefusesSettingsExtensions(t *testing.T) {
	closed := bakedPigletBinary(t, "pig-tern", closedPigletYAML)
	wantClosedRefusal(t, pigletBinarySettingsExtensionsRefusal(closed, []string{"./x"}, nil), "settings.extensions")
	wantClosedRefusal(t, pigletBinarySettingsExtensionsRefusal(closed, nil, []string{"./x"}), "settings.extensions")
	if got := pigletBinarySettingsExtensionsRefusal(closed, nil, nil); got != "" {
		t.Fatalf("empty settings refused: %q", got)
	}
	open := bakedPigletBinary(t, "pig-tern", openPigletYAML)
	if got := pigletBinarySettingsExtensionsRefusal(open, []string{"./x"}, []string{"./y"}); got != "" {
		t.Fatalf("open Binary refused settings.extensions: %q", got)
	}
}
