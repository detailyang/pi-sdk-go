package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// Pi's RPC rebindSession subscribes its event writer before `await session.bindExtensions()` (rpc-mode.ts, Pi beffcde92dea), so the events a session_start
// handler emits are written. In rpcHost.bind the Session's writer (forward) and name listener subscribe before the session_start emit (announce), and no RPC
// sink waits on a "writing" flag: the flag is how RPC mode held the events back before.
func TestRPCWritersSubscribeBeforeSessionStart(t *testing.T) {
	fset := token.NewFileSet()
	files, err := filepath.Glob("rpc_*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if ident, ok := node.(*ast.Ident); ok && ident.Name == "writing" {
				t.Errorf("%s: %s names a writing flag; RPC mode's writers are subscribed before session_start and write from the first event", name, fset.Position(ident.Pos()))
			}
			return true
		})
	}

	file, err := parser.ParseFile(fset, "rpc_mode_runtime.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var bind *ast.FuncDecl
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "bind" && fn.Recv != nil {
			bind = fn
		}
	}
	if bind == nil {
		t.Fatal("rpc_mode_runtime.go: rpcHost.bind not found")
	}
	// The reload path announces before the Session's writer exists to reuse it; the last announce is the first bind's.
	var forward, lastAnnounce token.Pos
	var subscribes []token.Pos
	ast.Inspect(bind.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if selector, ok := call.Fun.(*ast.SelectorExpr); ok {
			switch selector.Sel.Name {
			case "forward":
				forward = call.Pos()
			case "announce":
				lastAnnounce = call.Pos()
			case "Subscribe":
				subscribes = append(subscribes, call.Pos())
			}
		}
		return true
	})
	if forward == token.NoPos || lastAnnounce == token.NoPos || len(subscribes) == 0 {
		t.Fatalf("rpc_mode_runtime.go: bind has forward at %v, announce at %v and %d Subscribe calls; update this test with what replaced them", forward, lastAnnounce, len(subscribes))
	}
	if forward > lastAnnounce {
		t.Errorf("rpc_mode_runtime.go: the event writer (forward) at %s comes after the session_start emit (announce) at %s; Pi subscribes before bindExtensions", fset.Position(forward), fset.Position(lastAnnounce))
	}
	for _, position := range subscribes {
		if position > lastAnnounce {
			t.Errorf("rpc_mode_runtime.go: the Session subscription at %s comes after the session_start emit at %s", fset.Position(position), fset.Position(lastAnnounce))
		}
	}
}
