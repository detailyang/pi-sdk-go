package cli

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// assertStripBuildOmits checks that stock cmd/pig links pkg and a build with the feature's tag does not.
func assertStripBuildOmits(t *testing.T, feature, pkg string) {
	t.Helper()
	tag := pigstrip.Tag(feature)
	if !slices.Contains(goListCmdPig(t, "", "-deps"), pkg) {
		t.Errorf("the stock cmd/pig does not link %s", pkg)
	}
	if slices.Contains(goListCmdPig(t, tag, "-deps"), pkg) {
		t.Errorf("a %s build of cmd/pig links %s", tag, pkg)
	}
}
