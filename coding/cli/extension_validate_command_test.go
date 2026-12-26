package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/packagemanager"
)

func containsString(values []string, want string) bool {
	return slices.Contains(values, want)
}

func validateOnlySDKFixture(t *testing.T) string {
	t.Helper()
	fixture, err := filepath.Abs(filepath.Join("..", "extension", "host", "subprocess", "testdata", "sdk-fixture"))
	if err != nil {
		t.Fatal(err)
	}
	return fixture
}

func validateOnlyFixtureEnv(t *testing.T) (home, agentDir string) {
	t.Helper()
	home = shortTempDir(t)
	agentDir = filepath.Join(home, "agent")
	t.Setenv("PIG_HOME", home)
	t.Setenv("PIG_CODING_AGENT_DIR", agentDir)
	t.Setenv("PIG_OFFLINE", "")
	t.Setenv("PI_OFFLINE", "")
	t.Chdir(t.TempDir())
	return home, agentDir
}

func validateOnlyGitFixture(t *testing.T, fixture string) string {
	t.Helper()
	work := filepath.Join(t.TempDir(), "work")
	if err := os.CopyFS(work, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"-c", "user.name=Pig Test", "-c", "user.email=pig@example.test", "commit", "-q", "-m", "fixture"}} {
		if _, err := packagemanager.RunCmdInDir(work, "git", args...); err != nil {
			t.Fatal(err)
		}
	}
	bare := filepath.Join(t.TempDir(), "owner", "sdk-fixture.git")
	if err := os.MkdirAll(filepath.Dir(bare), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := packagemanager.RunCmd("git", "clone", "-q", "--bare", work, bare); err != nil {
		t.Fatal(err)
	}
	return "git:file://localhost/" + strings.TrimPrefix(filepath.ToSlash(bare), "/") + "@main"
}
