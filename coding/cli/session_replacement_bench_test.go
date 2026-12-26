package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// benchReplacementBuilder returns the process-fixed builder print mode uses, configured with one Node extension, and the startup build.
func benchReplacementBuilder(b testing.TB, extensions int) (*cliRuntimeBuilder, string, string) {
	b.Helper()
	home := b.TempDir()
	agentDir := filepath.Join(home, "agent")
	cwd := b.TempDir()
	b.Setenv("PIG_HOME", home)
	b.Setenv("PIG_CODING_AGENT_DIR", agentDir)
	b.Setenv("PIG_TEST_FAUX", "1")
	b.Setenv("PIG_TEST_REPLACE_LOG", filepath.Join(home, "replace.log"))
	fixture, err := filepath.Abs(filepath.Join("testdata", "session-replace.mjs"))
	if err != nil {
		b.Fatal(err)
	}
	args := []string{"--model", "test-faux/faux-1", "--print"}
	for i := range extensions {
		copyPath := filepath.Join(home, "ext", string(rune('a'+i)), "session-replace.mjs")
		data, err := os.ReadFile(fixture)
		if err != nil {
			b.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(copyPath), 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(copyPath, data, 0o644); err != nil {
			b.Fatal(err)
		}
		args = append(args, "-e", copyPath)
	}
	flags := parseArgs(args)
	settings := codingagent.NewSettingsManager(cwd, agentDir)
	builder := &cliRuntimeBuilder{
		mode: processAppMode(flags), flags: flags, agentDir: agentDir, launchCWD: cwd,
		settingsManager: settings, settingsDiagnostics: codingagent.CollectSettingsDiagnostics(settings),
		startupUIOptions: startupUIOptions(flags, false, cwd, agentDir, settings),
		trustStore:       codingagent.NewProjectTrustStore(agentDir), trustByCWD: map[string]bool{},
		stageExtensionSDKs: func() error { return nil },
	}
	return builder, cwd, agentDir
}

// BenchmarkSessionReplacementPhases times the parts of one replacement build separately: buildResources (trust, services, resource discovery and the extension host load), buildSession (model, tools and system prompt) and the release that stops the extension host and closes Services. The sum is the factory's cost outside Session construction.
func BenchmarkSessionReplacementPhases(b *testing.B) {
	for _, extensions := range []int{1, 4} {
		b.Run(map[int]string{1: "1ext", 4: "4ext"}[extensions], func(b *testing.B) {
			builder, cwd, _ := benchReplacementBuilder(b, extensions)
			testenv.PathOf(b, "node")
			ctx := context.Background()
			manager, err := coding.NewInMemorySessionManager(cwd)
			if err != nil {
				b.Fatal(err)
			}
			var resources, session, release time.Duration
			for range b.N {
				in := cliBuildInput{CWD: cwd, Manager: manager}
				t0 := time.Now()
				build, err := builder.buildResources(ctx, in)
				if err != nil {
					b.Fatal(err)
				}
				t1 := time.Now()
				if err := builder.buildSession(ctx, build, in); err != nil {
					b.Fatal(err)
				}
				t2 := time.Now()
				if build.Host != nil {
					build.Host.Shutdown("benchmark")
				}
				build.Services.Close()
				t3 := time.Now()
				resources += t1.Sub(t0)
				session += t2.Sub(t1)
				release += t3.Sub(t2)
			}
			n := float64(b.N)
			b.ReportMetric(float64(resources.Microseconds())/1000/n, "buildResources-ms/op")
			b.ReportMetric(float64(session.Microseconds())/1000/n, "buildSession-ms/op")
			b.ReportMetric(float64(release.Microseconds())/1000/n, "release-ms/op")
		})
	}
}
