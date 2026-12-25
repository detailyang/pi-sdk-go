package ai

import (
	"fmt"
	"runtime/debug"

	"github.com/Pi-in-Go/PiG/internal/stackprime"
)

func (builder *assistantStreamBuilder) runResponse(run func() error) {
	stackprime.Prime()
	if builder.abort != nil {
		defer builder.abort()
	}
	if err := recoverResponse(run); err != nil {
		reason := StopReasonError
		if builder.ctx.Err() != nil {
			reason = StopReasonAborted
		}
		_ = builder.responseTurn(func() error {
			builder.failUnfinished(reason, err)
			return nil
		})
	}
}

// recoverResponse reports a panic of run as its error. Pi's provider streams run in an async function whose catch turns any throw into the
// stream's error event; an unrecovered panic here would end the process, which may hold other sessions.
// pig additive (D671).
func recoverResponse(run func() error) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = fmt.Errorf("provider stream panicked: %v\n%s", value, debug.Stack())
		}
	}()
	return run()
}
