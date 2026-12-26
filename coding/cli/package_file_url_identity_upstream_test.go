package cli

import (
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// package-manager.ts:1373-1393,1428-1433 packageSourcesMatch computes the stored
// key, then the input key, for each configured package; resolvePath throws for an
// invalid file: URL, so `pi remove` reports that error instead of "No matching
// package found". With no configured packages nothing is resolved (Pi 0.87.1
// prints "No matching package found" then).
func TestRemoveInvalidFileURLSourceSurfacesResolveError(t *testing.T) {
	cwd := t.TempDir()
	agentDir := filepath.Join(t.TempDir(), "agent")
	t.Setenv("PIG_CODING_AGENT_DIR", agentDir)
	sm := codingagent.NewSettingsManager(cwd, agentDir)
	removed, err := packageManagerFor(cwd, sm, nil).RemoveSourceFromSettings("file:///a%2Fb", false)
	if err != nil || removed {
		t.Fatalf("empty packages: removed=%t err=%v; want false, nil", removed, err)
	}
	if err := sm.SetPackages([]codingagent.PackageSource{{Source: "../pkg"}}); err != nil {
		t.Fatal(err)
	}
	removed, err = packageManagerFor(cwd, sm, nil).RemoveSourceFromSettings("file:///a%2Fb", false)
	if removed || err == nil || err.Error() != invalidFileURLMessage() {
		t.Fatalf("removed=%t err=%v; want %q", removed, err, invalidFileURLMessage())
	}
	if err := sm.SetPackages([]codingagent.PackageSource{{Source: "file:///a%2Fb"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := packageManagerFor(cwd, sm, nil).RemoveSourceFromSettings("../pkg", false); err == nil || err.Error() != invalidFileURLMessage() {
		t.Fatalf("stored invalid URL: err=%v; want %q", err, invalidFileURLMessage())
	}
}

// package-manager.ts:1059-1077 update(source) computes getPackageIdentity(source)
// before scanning settings, so an invalid file: URL fails even with no packages.
func TestUpdateInvalidFileURLSourceSurfacesResolveError(t *testing.T) {
	cwd := t.TempDir()
	agentDir := filepath.Join(t.TempDir(), "agent")
	t.Setenv("PIG_CODING_AGENT_DIR", agentDir)
	sm := codingagent.NewSettingsManager(cwd, agentDir)
	if err := packageManagerFor(cwd, sm, nil).Update("file:///a%2Fb"); err == nil || err.Error() != invalidFileURLMessage() {
		t.Fatalf("update error = %v; want %q", err, invalidFileURLMessage())
	}
}

// package-manager.ts:824-831 addSourceToSettings uses findIndex over packageSourcesMatch, so a stored invalid file: URL ahead of any match throws.
func TestAddSourceSurfacesStoredInvalidFileURL(t *testing.T) {
	cwd := t.TempDir()
	agentDir := filepath.Join(t.TempDir(), "agent")
	sm := codingagent.NewSettingsManager(cwd, agentDir)
	if err := sm.SetPackages([]codingagent.PackageSource{{Source: "file:///a%2Fb"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := packageManagerFor(cwd, sm, nil).AddSourceToSettings("npm:left-pad", false); err == nil || err.Error() != invalidFileURLMessage() {
		t.Fatalf("add error = %v; want %q", err, invalidFileURLMessage())
	}
	if got := sm.GetGlobalSettings().Packages; len(got) != 1 {
		t.Fatalf("packages changed after the failure: %+v", got)
	}
}
