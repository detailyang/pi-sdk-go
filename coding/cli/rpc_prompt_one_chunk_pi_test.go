package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/coding/pigversion"
)

// rpcOneChunkStep writes its records in one write, if it has any, and reads records until one has the tag until.
type rpcOneChunkStep struct {
	write []string
	until string
}

// rpcOneChunkTag names the records that tell how a prompt was answered and whether it ran: a response by its id and its disposition, error
// or isStreaming, and the run events.
func rpcOneChunkTag(r rpcRecord) string {
	switch r["type"] {
	case "response":
		data, _ := r["data"].(map[string]any)
		switch {
		case r["success"] != true:
			return fmt.Sprintf("%v:error:%v", r["id"], r["error"])
		case r["command"] == "get_state":
			return fmt.Sprintf("%v:streaming=%v", r["id"], data["isStreaming"])
		}
		return fmt.Sprintf("%v:%v", r["id"], data["disposition"])
	case "agent_start", "agent_end", "agent_settled":
		return fmt.Sprint(r["type"])
	}
	return ""
}

// startPiRPCFaux starts the pinned Pi in RPC mode with Pi's test-faux provider, env and the further arguments args.
func startPiRPCFaux(t *testing.T, env []string, args ...string) *rpcProcess {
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
	argv := append([]string{filepath.Join(piRoot, "dist", "cli.js"), "--mode", "rpc", "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-session", "--model", "test-faux/faux-1",
		"-e", filepath.Join(root, "test", "parity", "testdata", "test-faux-provider.ts")}, args...)
	return startJSONLProcessAt(t, t.TempDir(), append([]string{"HOME=" + home, "PI_CODING_AGENT_DIR=" + filepath.Join(home, "agent")}, env...), node, argv...)
}
