package cli

import (
	"context"

	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/coding/extension"
)

// printStartup carries the startup-only inputs of the first print-mode Session.
type printStartup struct {
	Manager     *coding.SessionManager
	ResumePath  string
	SessionName string
	SessionDir  string
	NoSession   bool
	SessionID   string
	CWDOverride *string
}

// rebuild constructs the destination cwd's build for a replacement Session.
func (b *cliRuntimeBuilder) rebuild(ctx context.Context, options coding.CreateAgentSessionRuntimeOptions) (*cliBuild, error) {
	if b.buildMu != nil {
		// pig additive (D232): a --listen server started with --listen-share-extensions runs one build at a time, a replacement's included; a default one has no buildMu.
		b.buildMu.Lock()
		defer b.buildMu.Unlock()
	}
	manager := options.SessionManager
	in := cliBuildInput{
		CWD:        options.CWD,
		Manager:    manager,
		Continuing: len(manager.BuildSessionContext().Messages) > 0,
	}
	if options.ProjectTrustContext != nil {
		// The replacement's trust prompt uses the live extension UI the context carries (agent-session-runtime.ts:219).
		in.ProjectTrustUI, _ = options.ProjectTrustContext.UI.(extension.UIContext)
	}
	return b.buildFor(ctx, in)
}

// buildFor builds the cwd-bound resources and Session inputs in selects.
func (b *cliRuntimeBuilder) buildFor(ctx context.Context, in cliBuildInput) (*cliBuild, error) {
	build, err := b.buildResources(ctx, in)
	if err != nil {
		return nil, err
	}
	// A replacement whose extensions fail to load still starts, as Pi's does: the load errors stay in the extension host for the mode to list.
	if err := b.buildSession(ctx, build, in); err != nil {
		return nil, b.discardBuild(build, "build failed", err)
	}
	if build.ModelErr != nil {
		return nil, b.discardBuild(build, "model selection failed", cliCLIError("%v", build.ModelErr))
	}
	return build, nil
}

// discardBuild releases a build no Session owns and returns err.
func (b *cliRuntimeBuilder) discardBuild(build *cliBuild, reason string, err error) error {
	if build.Host != nil {
		build.Host.Shutdown(reason)
	}
	build.Services.Close()
	return err
}
