package cli

import (
	"context"
	"io"
	"os"
	"time"
)

// rpcTransport belongs to one embedded session. The caller owns the streams.
type rpcTransport struct {
	in     io.Reader
	out    io.Writer
	stderr io.Writer
	exit   func(int)
}

func (t rpcTransport) errorOutput() io.Writer {
	if t.stderr == nil {
		return os.Stderr
	}
	return t.stderr
}

// Bound the final flush when the caller has stopped reading responses.
func flushConnectionTail(tail *stdoutQueue) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tail.Wait(ctx)
}
