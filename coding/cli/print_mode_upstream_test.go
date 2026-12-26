package cli

// pi: packages/coding-agent/src/modes/print-mode.ts

import (
	"github.com/Pi-in-Go/PiG/coding/extension"
)

func printShutdownProbe(events *[]extension.SessionShutdownEvent, inputs *[]extension.InputEvent) extension.Extension {
	return extension.Extension{Path: "print-shutdown-probe", Handlers: map[string][]extension.HandlerFn{
		"session_shutdown": {func(args ...any) (any, error) {
			*events = append(*events, args[0].(extension.SessionShutdownEvent))
			return nil, nil
		}},
		"input": {func(args ...any) (any, error) {
			*inputs = append(*inputs, args[0].(extension.InputEvent))
			return nil, nil
		}},
	}}
}
