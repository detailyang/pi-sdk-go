//go:build !pig_strip_llama_cpp

package cli

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// A Piglet that strips llama.cpp at runtime acts like a Binary that compiled it out: no llama.cpp entry among the built-in
// extensions, so no llama.cpp provider or /llama, even for an explicit `-e builtin:llama.cpp`. Stock has the entry.
func TestRuntimeStripLlamaLoadsNoExtension(t *testing.T) {
	t.Setenv("LLAMA_BASE_URL", "")
	t.Setenv("LLAMA_API_KEY", "")
	if entries := llamaInlineExtensions(); len(entries) != 1 || entries[0].(extension.NamedInlineExtension).Name != llamaBuiltinName {
		t.Fatalf("stock llama.cpp entries = %+v", entries)
	}

	t.Cleanup(pigstrip.Strip(pigstrip.ListExtensions, llamaBuiltinName))
	if entries := llamaInlineExtensions(); entries != nil {
		t.Fatalf("stripped llama.cpp entries = %+v, want none", entries)
	}
	if slices.ContainsFunc(nativeBuiltInExtensions(nil, nil), func(entry extension.InlineExtension) bool {
		named, ok := entry.(extension.NamedInlineExtension)
		return ok && named.Name == llamaBuiltinName
	}) {
		t.Fatal("stripped nativeBuiltInExtensions still lists llama.cpp")
	}
}
