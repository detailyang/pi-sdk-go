package runtimecell_test

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// runnerDeadline is a Cmd.Cancel that records what the runner was doing, then
// kills it. killed reports whether the kill succeeded: a runner that exited on
// its own as the deadline passed keeps its own exit error.
type runnerDeadline struct {
	beforeKill string
	killed     bool
}

func (d *runnerDeadline) cancel(cmd *exec.Cmd) func() error {
	return func() error {
		d.beforeKill = describeProcess(cmd.Process.Pid)
		err := cmd.Process.Kill()
		d.killed = err == nil
		return err
	}
}

func writeRustFactoryCrate(t *testing.T, packageName, extName, toolName string) string {
	t.Helper()
	dir := t.TempDir()
	sdkRoot, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "extensions", "sdk-rs"))
	if err != nil {
		t.Fatal(err)
	}
	cargo := fmt.Sprintf("[package]\nname = %q\nversion = \"0.0.0\"\nedition = \"2024\"\n\n[dependencies]\npig-sdk = { path = %q }\n", packageName, filepath.ToSlash(sdkRoot))
	if err := os.WriteFile(filepath.Join(dir, "Cargo.toml"), []byte(cargo), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	src := fmt.Sprintf(`use pig_sdk::{empty_schema, Extension, ToolResult};

pub fn new_extension() -> Extension {
    let mut ext = Extension::new(%q);
    ext.tool(%q, "test tool", empty_schema(), |_ctx, _params| ToolResult::text("ok"));
    ext
}
`, extName, toolName)
	if err := os.WriteFile(filepath.Join(dir, "src", "lib.rs"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func unixListenerRust(t *testing.T) (net.Listener, func()) {
	t.Helper()
	// A private directory per listener: time-derived names can repeat on
	// hosts with a coarse clock (Windows), and two listeners then collide.
	// ShortTempDir keeps the socket path within sun_path at any TEMP length.
	dir := testenv.ShortTempDir(t, "pig-rspack-")
	path := filepath.Join(dir, "cell.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	return ln, func() { _ = ln.Close() }
}

func acceptRegisterRust(t *testing.T, ln net.Listener) *subprocess.RegisterPayload {
	t.Helper()
	// A runner that exits before connecting must fail the test, not block Accept.
	if unix, ok := ln.(*net.UnixListener); ok {
		if err := unix.SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	conn, err := ln.Accept()
	if err != nil {
		t.Fatalf("runner did not connect: %v", err)
	}
	defer func() { _ = conn.Close() }()
	var hdr [4]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		t.Fatalf("read header: %v", err)
	}
	data := make([]byte, binary.BigEndian.Uint32(hdr[:]))
	if _, err := io.ReadFull(conn, data); err != nil {
		t.Fatalf("read payload: %v", err)
	}
	var env subprocess.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if env.Type != subprocess.MsgRegister || env.Register == nil {
		t.Fatalf("envelope = %+v, want register", env)
	}
	ready := subprocess.Envelope{Type: subprocess.MsgReady, Ready: &subprocess.ReadyPayload{Cwd: t.TempDir(), Width: 80}}
	readyData, _ := json.Marshal(ready)
	binary.BigEndian.PutUint32(hdr[:], uint32(len(readyData)))
	_, _ = conn.Write(hdr[:])
	_, _ = conn.Write(readyData)
	return env.Register
}
