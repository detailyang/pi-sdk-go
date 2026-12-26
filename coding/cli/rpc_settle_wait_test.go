package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/coding/pigversion"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// rpcSettlePeer is the TCP peer of the testdata/rpc-settle-wait extensions: a handler or command of theirs dials it, announces itself with a "waiting" line and returns when the peer writes a line back.
type rpcSettlePeer struct {
	t  *testing.T
	ln net.Listener
}

func newRPCSettlePeer(t *testing.T) *rpcSettlePeer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return &rpcSettlePeer{t: t, ln: ln}
}

func (p *rpcSettlePeer) addr() string { return p.ln.Addr().String() }

// accept returns the connection of the next waiting handler once it announced itself, so the handler is known to be inside its wait.
func (p *rpcSettlePeer) accept() net.Conn {
	p.t.Helper()
	deadline := time.Now().Add(testbudget.Wait(p.t))
	if tcp, ok := p.ln.(*net.TCPListener); ok {
		_ = tcp.SetDeadline(deadline)
	}
	conn, err := p.ln.Accept()
	if err != nil {
		p.t.Fatalf("no handler dialed the peer: %v", err)
	}
	p.t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetReadDeadline(deadline)
	if line, err := bufio.NewReader(conn).ReadString('\n'); err != nil || line != "waiting\n" {
		p.t.Fatalf("handler announced %q, %v; want \"waiting\"", line, err)
	}
	return conn
}

// rpcSettleImplementation starts testdata/rpc-settle-wait in one SDK realization, or Pi itself, with the peer at addr.
type rpcSettleImplementation struct {
	name  string
	start func(t *testing.T, env ...string) *rpcProcess
}

func startRPCSettleWaitPi(t *testing.T, extraEnv ...string) *rpcProcess {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	piRoot := filepath.Join(root, "extensions", "sdk-ts", "node_modules", "@earendil-works", "pi-coding-agent")
	metadata, err := os.ReadFile(filepath.Join(piRoot, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct{ Version string }
	if err := json.Unmarshal(metadata, &pkg); err != nil || pkg.Version != pigversion.UpstreamPackageVersion {
		t.Fatalf("Pi version = %q, %v", pkg.Version, err)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	env := []string{"HOME=" + home, "PI_CODING_AGENT_DIR=" + filepath.Join(home, "agent")}
	env = append(env, extraEnv...)
	args := []string{filepath.Join(piRoot, "dist", "cli.js"), "--mode", "rpc", "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-session", "--model", "test-faux/faux-1",
		"-e", filepath.Join(root, "test", "parity", "testdata", "test-faux-provider.ts"), "-e", filepath.Join(root, "coding", "cli", "testdata", "rpc-settle-wait.mjs")}
	return startJSONLProcessAt(t, t.TempDir(), env, node, args...)
}

// buildRustSettleWait builds testdata/rpc-settle-wait-rs once per test process and returns the executable.
func buildRustSettleWait(t *testing.T) string {
	t.Helper()
	return buildRustSDKFixture(t, "rpc-settle-wait-rs")
}

// rpcLabel names a record for an order assertion: a response by its id, anything else by its type.
func rpcLabel(r rpcRecord) string {
	if id, ok := r["id"].(string); ok && r["type"] == "response" {
		return "response " + id
	}
	return fmt.Sprint(r["type"])
}

// startWaitingNodeInput starts impl with an input handler that waits on the peer, sends the prompt p and returns once the handler is inside its wait.
func startWaitingNodeInput(t *testing.T, impl rpcSettleImplementation, env ...string) (*rpcProcess, net.Conn) {
	t.Helper()
	peer := newRPCSettlePeer(t)
	p := impl.start(t, append([]string{"RPC_SETTLE_INPUT_ADDR=" + peer.addr()}, env...)...)
	awaitReady(p)
	p.sendJSON(map[string]any{"id": "p", "type": "prompt", "message": "hello"})
	return p, peer.accept()
}

// rpcWaitLabels consumes records until done reports true and returns the labels of the ones that order a conversation with a waiting handler: responses, extension errors and the run's start, end and settle.
func rpcWaitLabels(p *rpcProcess, what string, done func(rpcRecord) bool) []string {
	var labels []string
	p.await(what, func(r rpcRecord) bool {
		switch r["type"] {
		case "response", "extension_error", "agent_start", "agent_end", "agent_settled":
			labels = append(labels, rpcLabel(r))
		}
		return done(r)
	})
	return labels
}

func rpcResponseTo(id string) func(rpcRecord) bool {
	return func(r rpcRecord) bool { return r["type"] == "response" && r["id"] == id }
}
