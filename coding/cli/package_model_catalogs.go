package cli

// Ports packages/coding-agent/src/package-manager-cli.ts:583-615.

import (
	"context"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
)

type packageModelRuntime interface {
	Refresh(context.Context, ...ai.ModelsRefreshOptions) ai.ModelsRefreshResult
}

var createPackageModelRuntime = func(ctx context.Context, options coding.CreateModelRuntimeOptions) (packageModelRuntime, error) {
	return coding.CreateModelRuntime(ctx, options)
}
