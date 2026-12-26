//go:build linux

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding/piglogin"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// D2: an extension or Piglet adds a sprite to /sprite with ctx.ui.registerSprite. These tests run the real binary in a
// pseudo-terminal with a real Go, Python and Rust extension: the sprite appears in /sprite list, /sprite set saves it and
// the header draws its head at once, a restart with the extension keeps it, and a restart without the extension draws
// the default head while the saved choice stays.

// spriteProbePig is the standard pig; spriteProbeBlue colors its body, so the header shows the sprite by that color.
const (
	spriteProbeBlue    = "91;141;239"
	spriteProbeDefault = "72;163;129"
)

var spriteProbePig = []string{
	"................", "...OOOO..OOOO...", "...OeeO..OeeO...", "..OeePPPPPPeeO..",
	".OPPPpPPPPpPPPO.", ".OPPWWPPPPWWPPO.", ".OPPWKPPPPKWPPO.", ".OPbbPssssPbbPO.",
	".OPPPsKssKsPPPO.", ".OPPPPssssPPPPO.", ".OPPPPPPPPPPPPO.", "..OPPPPPPPPPPO..",
	"...OOOOOOOOOO...", "................",
}

func spriteProbeSources() (goSource, pySource, rsSource string) {
	pig, _ := json.Marshal(spriteProbePig)
	palette := `{"O": "#18141E", "K": "#18141E", "W": "#FFFFFF", "P": "#5B8DEF", "p": "#8FB2F5", "s": "#3D6BC4", "b": "#F49AA6", "e": "#4A7BD8"}`
	goSource = fmt.Sprintf(`package spriteprobe

import (
	"encoding/json"

	sdk "github.com/Pi-in-Go/PiG/extensions/sdk"
)

func Extension() *sdk.Extension {
	ext := sdk.New("spriteprobe")
	ext.OnSessionStart(func(ctx sdk.Context, _ map[string]any) (any, error) {
		var mascot []string
		var palette map[string]string
		_ = json.Unmarshal([]byte(%q), &mascot)
		_ = json.Unmarshal([]byte(%q), &palette)
		return nil, ctx.RegisterSprite(sdk.SpriteDefinition{ID: "blue-pig", Name: "Blue PiG", Tagline: "Registered by a Go extension.", Mascot: mascot, Palette: palette})
	})
	return ext
}
`, pig, palette)
	pySource = fmt.Sprintf(`import json
import os
import sys

sys.path.insert(0, os.environ["PIG_SDK_PY_ROOT"])
import pig_sdk


def new_extension() -> pig_sdk.Extension:
    ext = pig_sdk.Extension("spriteprobe")

    def start(ctx, _event):
        ctx.register_sprite(pig_sdk.SpriteDefinition(
            id="blue-pig", name="Blue PiG", tagline="Registered by a Python extension.",
            mascot=json.loads(%q), palette=json.loads(%q)))

    ext.on_event("session_start", start)
    return ext
`, pig, palette)
	rsSource = fmt.Sprintf(`use pig_sdk::{Extension, SpriteDefinition};

pub fn new_extension() -> Extension {
    let mut ext = Extension::new("spriteprobe");
    ext.on_event("session_start", |ctx, _data| {
        let mascot: Vec<String> = serde_json::from_str(%q).unwrap();
        let palette = serde_json::from_str(%q).unwrap();
        let _ = ctx.register_sprite(&SpriteDefinition {
            id: "blue-pig".to_string(),
            name: "Blue PiG".to_string(),
            tagline: "Registered by a Rust extension.".to_string(),
            mascot,
            palette,
        });
        None
    });
    ext
}
`, pig, palette)
	return goSource, pySource, rsSource
}

func writeSpriteProbe(t *testing.T, language string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "spriteprobe")
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	goSource, pySource, rsSource := spriteProbeSources()
	switch language {
	case "go":
		write("go.mod", fmt.Sprintf("module example.com/spriteprobe\n\ngo 1.26\n\nrequire github.com/Pi-in-Go/PiG/extensions/sdk v0.3.0\n\nreplace github.com/Pi-in-Go/PiG/extensions/sdk => %s\n", filepath.Join(fixtureSourceRoot, "extensions", "sdk")))
		write("extension.go", goSource)
	case "py":
		write("spriteprobe.py", pySource)
	case "rs":
		write("Cargo.toml", fmt.Sprintf("[package]\nname = \"spriteprobe\"\nversion = \"0.1.0\"\nedition = \"2024\"\npublish = false\n\n[dependencies]\npig-sdk = { path = %q }\nserde_json = \"1\"\n", filepath.Join(fixtureSourceRoot, "extensions", "sdk-rs")))
		write("src/lib.rs", rsSource)
	}
	return root
}

// prebuildExtension loads the extension at probe once in print mode, so it is built and cached under pigHome before a
// pseudo-terminal session starts. The build is the one step whose duration no per-wait budget can bound: cargo locks the
// package's shared target directory (internal/testenv.SharedCargoTargetDir), so a Rust build waits for every other build
// into it, in this package and in any other run on the host that shares the cache, and a cold target compiles every SDK
// dependency first. Inside a session the build comes before the header, so the first wait covered it and failed with
// "Building extensions [0/1]" as the last output once the queue and the compile outlasted testbudget.Wait. Here the wait
// is the process's exit, which ends the moment the build and the run finish; a build that never ends fails at the go test
// deadline. env adds to the probe's environment.
func prebuildExtension(t *testing.T, binary, pigHome, agentDir, probe string, env ...string) {
	t.Helper()
	seedFirstRunDone(t, agentDir)
	cmd := exec.CommandContext(t.Context(), binary, "-e", probe, "--model", "test-faux/faux-1", "--mode", "text", "-p", "What is 20+22?")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "PIG_HOME="+pigHome, "PIG_CODING_AGENT_DIR="+agentDir, "PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic")
	cmd.Env = append(cmd.Env, env...)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the probe in print mode: %v\n%s", err, output)
	}
}

// spriteSession is one interactive PiG process in a pseudo-terminal.
type spriteSession struct {
	t      *testing.T
	master *os.File
	output *ptyOutput
	exited chan struct{}
}

func startSpriteSession(t *testing.T, binary, pigHome, agentDir string, args ...string) *spriteSession {
	t.Helper()
	seedFirstRunDone(t, agentDir)
	// 50 rows keep the header on screen below the /sprite list output and any managed-tool warnings, so /sprite set
	// redraws it in view.
	master, slave := openPTY(t, 50, 120)
	cmd := exec.Command(binary, append(args, "--model", "test-faux/faux-1")...)
	cmd.Dir = t.TempDir()
	// PIG_OFFLINE keeps managed-tool setup from downloading fd and rg when they are not on PATH; it warns instead. While
	// a download runs, Enter keeps the text and shows "Startup is still in progress" (interactive-mode.ts
	// handleStartupSubmit), so a command typed early would never run.
	cmd.Env = append(os.Environ(), "PIG_HOME="+pigHome, "PIG_CODING_AGENT_DIR="+agentDir, "PIG_TEST_FAUX=1", "PIG_OFFLINE=1",
		"PIG_TEST_FAUX_SCENARIO=parity-basic", "TERM=xterm-256color", "COLORTERM=truecolor")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start pig: %v", err)
	}
	_ = slave.Close()
	s := &spriteSession{t: t, master: master, output: &ptyOutput{}, exited: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(s.exited) }()
	go func() { _, _ = io.Copy(s.output, master) }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-s.exited
		_ = master.Close()
	})
	return s
}

func (s *spriteSession) await(stage string, mark int, marker string) {
	s.t.Helper()
	budget := testbudget.Wait(s.t)
	deadline := time.Now().Add(budget)
	for time.Now().Before(deadline) {
		select {
		case <-s.exited:
			s.t.Fatalf("pig exited %s; last output: %q", stage, s.tail())
		default:
		}
		if bytes.Contains(s.output.since(mark), []byte(marker)) {
			s.output.waitQuiet(mark, []byte(marker), 300*time.Millisecond, budget)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.t.Fatalf("%s: %q never appeared; last output: %q", stage, marker, s.tail())
}

func (s *spriteSession) tail() string {
	all := s.output.since(0)
	return string(all[max(0, len(all)-3000):])
}

func (s *spriteSession) send(text string) int {
	s.t.Helper()
	mark := s.output.mark()
	if _, err := s.master.WriteString(text); err != nil {
		s.t.Fatal(err)
	}
	return mark
}

func savedSprite(t *testing.T, pigHome string) string {
	t.Helper()
	data, err := os.ReadFile(piglogin.StatePath(pigHome))
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Variant string `json:"variant"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	return state.Variant
}
