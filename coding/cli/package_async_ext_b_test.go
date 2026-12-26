package cli

// pi: packages/coding-agent/src/package-manager-cli.ts

import (
	"context"

	"github.com/Pi-in-Go/PiG/ai"
)

type scriptedModelRuntime struct {
	refresh func(context.Context) ai.ModelsRefreshResult
}

func (r scriptedModelRuntime) Refresh(ctx context.Context, _ ...ai.ModelsRefreshOptions) ai.ModelsRefreshResult {
	return r.refresh(ctx)
}
