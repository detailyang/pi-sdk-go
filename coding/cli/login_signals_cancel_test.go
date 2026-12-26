package cli

import (
	"context"

	"github.com/Pi-in-Go/PiG/ai"
)

// contextLoginProvider is a provider that, like every provider of PiG, implements LoginContext: its login waits for the command to end it.
type contextLoginProvider struct {
	callbackLoginProvider
	started chan struct{}
}

func (p contextLoginProvider) LoginContext(ctx context.Context, _ ai.OAuthLoginCallbacks) (ai.OAuthCredentials, error) {
	close(p.started)
	<-ctx.Done()
	return ai.OAuthCredentials{}, context.Cause(ctx)
}
