package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	piglet "github.com/Pi-in-Go/PiG/coding/piglet"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

var updatePigletInventory = flag.Bool("update-piglet-inventory", false, "rewrite testdata/piglet-inventory from the shipped Piglets")

const pigletInventoryDir = "testdata/piglet-inventory"

// shippedPigletInventory renders the inventory of the Piglet at path as the reviewed text form.
func shippedPigletInventory(t *testing.T, path, rel string) string {
	t.Helper()
	resolved, err := piglet.ResolveEffective(path)
	if err != nil {
		t.Fatalf("resolve %s: %v", rel, err)
	}
	p := resolved.Piglet
	var b strings.Builder
	fmt.Fprintf(&b, "# %s (%s)\n", p.Name, rel)
	b.WriteString("# regenerate: go test ./coding/cli -run '^TestShippedPigletInventory$' -update-piglet-inventory\n")
	strip := "none"
	if !p.Strip.IsEmpty() {
		var ids []string
		for _, id := range p.Strip.StrippedIDs() {
			ids = append(ids, id.SlotID()+"("+id.Disposition+")")
		}
		strip = strings.Join(ids, " ")
	}
	fmt.Fprintf(&b, "strip: %s\n", strip)
	toolsAllow := "all"
	if p.BuiltinTools != nil {
		toolsAllow = "[" + strings.Join(*p.BuiltinTools, ", ") + "]"
	}
	fmt.Fprintf(&b, "tools allow-list: %s\n", toolsAllow)
	discovery := piglet.Discovery{}
	if p.Discovery != nil {
		discovery = *p.Discovery
	}
	fmt.Fprintf(&b, "discovery.extensions: [%s]\n", strings.Join(discovery.Extensions, ", "))
	fmt.Fprintf(&b, "discovery.skills: [%s]\n", strings.Join(discovery.Skills, ", "))
	frontend := "pig"
	if p.HasFrontend() {
		frontend = "replaced"
	}
	fmt.Fprintf(&b, "slot frontend: %s\n", frontend)
	for _, entry := range p.Extensions {
		tools := "all"
		if entry.Tools != nil {
			tools = "[" + strings.Join(*entry.Tools, ", ") + "]"
		}
		// Resolution makes local origins absolute, in the OS's separators; the inventory names them relative to the module
		// root with slashes, so it reads the same on every OS.
		origins := make([]string, len(entry.Origins))
		for i, origin := range entry.Origins {
			origins[i] = origin
			if local, ok := strings.CutPrefix(origin, "local:"); ok && filepath.IsAbs(local) {
				if rel, err := filepath.Rel(testenv.ModuleRoot(t), local); err == nil {
					origins[i] = "local:" + filepath.ToSlash(rel)
				}
			}
		}
		fmt.Fprintf(&b, "extension %s origins=[%s] tools=%s\n", entry.Name, strings.Join(origins, ", "), tools)
	}
	for _, skill := range p.Skills {
		fmt.Fprintf(&b, "skill %s\n", skill.Name)
	}

	// The built-in surface: the same resolved Piglet without its own extensions, which the build would compile and
	// start, through the production strip and startup build.
	startup, err := piglet.ResolveEffective(path)
	if err != nil {
		t.Fatal(err)
	}
	startup.Piglet.Extensions = nil
	build := buildStripRuntime(t, startup.Piglet)
	for _, id := range pigstrip.Known(pigstrip.ListTools) {
		state := "inactive"
		switch {
		case pigstrip.Has(pigstrip.ListTools, id):
			state = "stripped"
		case slices.Contains(build.AgentToolNames, id):
			state = "active"
		}
		fmt.Fprintf(&b, "tools.%s %s\n", id, state)
	}
	loaded := builtinExtensionPaths(build)
	for _, id := range pigstrip.Known(pigstrip.ListExtensions) {
		state := "available"
		switch {
		case pigstrip.Has(pigstrip.ListExtensions, id):
			state = "stripped"
		case slices.Contains(loaded, "builtin:"+id):
			state = "loaded"
		}
		fmt.Fprintf(&b, "extensions.%s %s\n", id, state)
	}
	for _, list := range []string{pigstrip.ListCommands, pigstrip.ListAPIs, pigstrip.ListFeatures} {
		for _, id := range pigstrip.Known(list) {
			state := "kept"
			if pigstrip.Has(list, id) {
				state = "stripped"
			}
			fmt.Fprintf(&b, "%s.%s %s\n", list, id, state)
		}
	}
	return b.String()
}

// lineDiff lists the lines only want has (-) and only got has (+), in order.
func lineDiff(want, got string) string {
	wantLines, gotLines := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	for _, line := range wantLines {
		if !slices.Contains(gotLines, line) {
			fmt.Fprintf(&b, "- %s\n", line)
		}
	}
	for _, line := range gotLines {
		if !slices.Contains(wantLines, line) {
			fmt.Fprintf(&b, "+ %s\n", line)
		}
	}
	return b.String()
}
