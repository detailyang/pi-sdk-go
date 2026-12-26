package coding

import (
	"strconv"
	"strings"
	"testing"
)

// semverCore parses the major, minor and patch numbers of a release version, ignoring a +build suffix.
func semverCore(t *testing.T, version string) [3]int {
	t.Helper()
	core, _, _ := strings.Cut(version, "+")
	parts := strings.Split(core, ".")
	var numbers [3]int
	if len(parts) != 3 {
		t.Fatalf("version %q is not major.minor.patch", version)
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			t.Fatalf("version %q is not major.minor.patch", version)
		}
		numbers[i] = n
	}
	return numbers
}
