package cli

import (
	"testing"

	"github.com/Pi-in-Go/PiG/ai"
)

type upstreamJSONUpdate struct {
	wire       map[string]any
	usage      ai.Usage
	bytes      int
	runtimeCWD string
}

func assertDeltaOnlyUpstream(t *testing.T, wire map[string]any) {
	t.Helper()
	if _, present := wire["message"]; present {
		t.Error("wire update includes cumulative message")
	}
	inner, ok := wire["assistantMessageEvent"].(map[string]any)
	if !ok {
		t.Fatal("assistant event missing")
	}
	if _, present := inner["partial"]; present {
		t.Error("wire assistant event includes cumulative partial")
	}
}
