package codingagent

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// A Piglet that strips mermaid leaves a mermaid fence raw, as mermaid mode "off" does; stock draws it.
func TestRuntimeStripMermaidLeavesFenceRaw(t *testing.T) {
	const markdown = "```mermaid\nflowchart LR\nA --> B\n```\n"
	ctx := extension.MarkdownTransformContext{MessageType: extension.MarkdownMessageAssistant, AvailableWidth: 200}
	streaming := func() string { return "streaming" }
	if got := createMermaidMarkdownTransformer(streaming, nil)(markdown, ctx); got == markdown || !strings.Contains(got, "┌") {
		t.Fatalf("stock transformer left the diagram undrawn: %q", got)
	}
	t.Cleanup(pigstrip.Strip(pigstrip.ListFeatures, pigstrip.Mermaid))
	if got := createMermaidMarkdownTransformer(streaming, nil)(markdown, ctx); got != markdown {
		t.Fatalf("stripped transformer = %q, want the raw markdown", got)
	}
}
