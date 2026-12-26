// SPDX-License-Identifier: MIT

package crash

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Every goroutine, timer and cleanup that an embedded session can start is guarded: one that is not ends the embedding program when it panics.
func TestEveryLaunchIsGuarded(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", `{{if and .Module .Module.Main}}{{$d := .Dir}}{{range .GoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .IgnoredGoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{end}}`, "github.com/Pi-in-Go/PiG/coding/cli").Output()
	if err != nil {
		t.Fatal(err)
	}
	launches := 0
	for name := range strings.FieldsSeq(string(out)) {
		slashed := filepath.ToSlash(name)
		if strings.HasSuffix(name, "_test.go") || strings.Contains(slashed, "/internal/crash/") || strings.Contains(slashed, "/extensions/sdk/") || strings.HasSuffix(slashed, "/gen.go") {
			// The SDK runs in extension processes, or in a Piglet Binary; an embedding program compiles no extension in.
			continue
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		bad := func(n ast.Node, what string) { t.Errorf("%s: %s", files.Position(n.Pos()), what) }
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.GoStmt:
				launches++
				if !guarded(n.Call.Fun) && !isScopeDo(n.Call.Fun) {
					bad(n, "goroutine without defer crash.Recover()")
				}
			case *ast.CallExpr:
				selector, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || len(n.Args) == 0 {
					return true
				}
				receiver, _ := selector.X.(*ast.Ident)
				last := n.Args[len(n.Args)-1]
				switch name := selector.Sel.Name; {
				case name == "Go" || name == "TryGo":
					launches++
					if !guarded(last) && !ownGroup(selector) {
						bad(n, "task without defer crash.Recover() or crash.Guard")
					}
				case name == "AfterFunc" && receiver != nil && (receiver.Name == "time" || receiver.Name == "context"):
					launches++
					bad(n, "use crash.AfterFunc or crash.ContextAfterFunc")
				case name == "AddCleanup" && len(n.Args) == 3:
					launches++
					if !guarded(n.Args[1]) {
						bad(n, "cleanup without crash.Cleanup")
					}
				}
			}
			return true
		})
	}
	if launches < 300 {
		t.Fatalf("found %d launches; the audit no longer sees the engine", launches)
	}
}

// guarded reports whether fn is a literal that defers a recovery first, or is wrapped by one of the guards.
func guarded(fn ast.Expr) bool {
	switch fn := fn.(type) {
	case *ast.FuncLit:
		if len(fn.Body.List) == 0 {
			return true
		}
		first, ok := fn.Body.List[0].(*ast.DeferStmt)
		return ok && strings.HasSuffix(strings.ToLower(callee(first.Call)), "recoveruncaught") || ok && callee(first.Call) == "Recover"
	case *ast.CallExpr:
		name := callee(fn)
		return name == "Guard" || name == "Cleanup"
	}
	return false
}

func callee(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		return fn.Sel.Name
	case *ast.Ident:
		return fn.Name
	}
	return ""
}

// isScopeDo is the launch of a scope itself.
func isScopeDo(fn ast.Expr) bool {
	selector, ok := fn.(*ast.SelectorExpr)
	return ok && selector.Sel.Name == "Do"
}

// ownGroup is a call of a Go method that guards its task itself, or that starts no goroutine (toolchain.Go names the go command).
func ownGroup(call *ast.SelectorExpr) bool {
	switch receiver := call.X.(type) {
	case *ast.Ident:
		return receiver.Name == "toolchain" || receiver.Name == "m" || receiver.Name == "group"
	case *ast.SelectorExpr:
		return receiver.Sel.Name == "backgroundTasks"
	case *ast.CallExpr:
		return callee(receiver) == "taskGroup"
	}
	return false
}
