package cli

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// apiStripTag is the build tag that compiles api out of a Piglet Binary.
func apiStripTag(t *testing.T, api ai.API) string {
	t.Helper()
	if !slices.Contains(ai.StrippableAPIs(), api) {
		t.Fatalf("%s is not a strippable API", api)
	}
	return pigstrip.Tag(string(api))
}

// countLinkedWithPrefix counts the packages in deps whose import path starts with one of prefixes.
func countLinkedWithPrefix(deps []string, prefixes ...string) int {
	n := 0
	for _, dep := range deps {
		for _, prefix := range prefixes {
			if strings.HasPrefix(dep, prefix) {
				n++
				break
			}
		}
	}
	return n
}

// Mistral uses no package of its own, so a pig_strip_mistral_conversations build drops files: the ai package compiles
// mistral_stripped.go instead of the provider's mistral.go, mistral_reader.go and mistral_response_body.go.
func TestStripMistralConversationsBuildOmitsMistralFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("go list in -short mode")
	}
	tag := apiStripTag(t, ai.APIMistralConversations)
	goFiles := func(tags ...string) []string {
		args := append(append([]string{"list"}, tags...), "-f", `{{join .GoFiles "\n"}}`, "github.com/Pi-in-Go/PiG/ai")
		out, err := exec.Command("go", args...).Output()
		if err != nil {
			t.Fatalf("go %s: %v", strings.Join(args, " "), err)
		}
		return strings.Fields(string(out))
	}
	provider := []string{"mistral.go", "mistral_reader.go", "mistral_response_body.go"}
	stock, stripped := goFiles(), goFiles("-tags", tag)
	for _, file := range provider {
		if !slices.Contains(stock, file) {
			t.Errorf("the stock ai package does not compile %s", file)
		}
		if slices.Contains(stripped, file) {
			t.Errorf("a %s build of ai compiles %s", tag, file)
		}
	}
	if slices.Contains(stock, "mistral_stripped.go") || !slices.Contains(stripped, "mistral_stripped.go") {
		t.Errorf("mistral_stripped.go: stock %v, stripped %v", slices.Contains(stock, "mistral_stripped.go"), slices.Contains(stripped, "mistral_stripped.go"))
	}
}
