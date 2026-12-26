package cli

import (
	"context"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

type benchmarkModeRecorder struct{ calls *[]string }

func (m benchmarkModeRecorder) Init(context.Context) error {
	*m.calls = append(*m.calls, "init")
	return nil
}

func (m benchmarkModeRecorder) Stop(...codingagent.FullscreenExitOutput) error {
	*m.calls = append(*m.calls, "stop")
	return nil
}
