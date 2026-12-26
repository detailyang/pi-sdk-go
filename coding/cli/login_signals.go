package cli

import (
	"context"
	"os"
	"sync"
)

// commandSignals is the one cancellation source of a terminal authentication command. The first SIGINT, SIGTERM or SIGHUP cancels ctx, which every step of
// the command runs under, and is recorded for the command's end to reproduce with exitProcessBySignal once its cleanup is done. A further signal ends the process
// at once, without that cleanup, so a cleanup that stops answering never holds the process. A signal the process inherited as ignored (nohup's SIGHUP) stays ignored.
type commandSignals struct {
	ctx      context.Context
	cancel   context.CancelFunc
	incoming chan os.Signal
	stopped  chan struct{}
	stopOnce sync.Once

	mu    sync.Mutex
	first os.Signal
}
