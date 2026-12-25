// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"slices"
	"strings"
	"sync"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/codingagent/tools"
	"github.com/Pi-in-Go/PiG/internal/configroot"
	"github.com/Pi-in-Go/PiG/internal/sessionenv"
)

// pig additive (D671): Pi is one session per process. This file runs sessions inside a program that hosts many.

// EmbedProcess are the process-wide choices of a program that embeds sessions.
type EmbedProcess struct {
	// ConfigRoot holds the staged extension SDKs, the documentation bundle and the caches.
	ConfigRoot string
	// UsePiDirs selects Pi's project directory (.pi) and variable names.
	UsePiDirs bool
}

var embedOnce sync.Once

// SetupEmbedding applies the process-wide choices. Only the first call has an effect; it comes before the first session.
func SetupEmbedding(process EmbedProcess) {
	embedOnce.Do(func() {
		if process.ConfigRoot != "" {
			configroot.SetRoot(process.ConfigRoot)
		}
		if process.UsePiDirs {
			codingagent.SelectPiDirs()
		}
		enableViews()
		prepareDocsBundle()
		startupRegistrationRefreshReady.Store(true)
	})
}

// EmbeddedSession describes one session of an embedding program.
type EmbeddedSession struct {
	// Args are the command-line flags of the session, as `pig --mode rpc` takes them.
	Args []string
	// CWD is the working directory and AgentDir the agent directory. Both are absolute.
	CWD, AgentDir string
	// Env is the whole environment of the session, as KEY=VALUE entries: its credentials are read from it and its children inherit it.
	Env []string
	// In and Out carry the JSONL protocol. The session ends when In ends.
	In  io.Reader
	Out io.Writer
	// Stderr takes diagnostics; nil discards them.
	Stderr io.Writer
	// Extensions are the program's own extensions.
	Extensions []extension.InlineExtension
}

// RunEmbeddedRPC serves one `--mode rpc` session until its input ends or ctx is cancelled. It never exits the process, installs no signal handler
// and does not touch the process's standard streams or environment. The shells the session started are gone when it returns. A panic on the session's
// own goroutine is returned as an error.
func RunEmbeddedRPC(ctx context.Context, options EmbeddedSession) (err error) {
	if options.Stderr == nil {
		options.Stderr = io.Discard
	}
	session := sessionenv.New(options.Env)
	ctx, cancel := context.WithCancel(sessionenv.With(ctx, session))
	defer cancel()
	defer tools.KillSessionDetachedChildren(session)
	defer func() {
		if value := recover(); value != nil {
			err = fmt.Errorf("agent session panicked: %v\n%s", value, debug.Stack())
		}
	}()

	flags := parseArgs(options.Args)
	flags.Mode = "rpc"
	if err := embeddedFlagError(flags); err != nil {
		return err
	}
	if _, _, err := codingagent.RunMigrations(options.CWD, options.AgentDir); err != nil {
		return err
	}
	settings := codingagent.NewSettingsManager(options.CWD, options.AgentDir)
	ai.SetHTTPProxyDefault(settings.GetGlobalSettings().HTTPProxy)
	sessionDir := flags.SessionDir
	if sessionDir == "" {
		if sessionDir, err = settings.GetSessionDir(); err != nil {
			return err
		}
	}
	startup, err := resolveStartupSessionSelectionIn(flags, options.CWD, sessionDir)
	if err != nil {
		return err
	}
	if startup.missingCWD != nil {
		return startup.missingCWD
	}
	if startup.crossProject != nil {
		return fmt.Errorf("session belongs to another project: %s", startup.crossProject.cwd)
	}
	name, err := sessionNameFromFlags(flags)
	if err != nil {
		return err
	}
	if applied, err := startup.applyName(name); err != nil {
		return fmt.Errorf("set session name: %w", err)
	} else if applied {
		name = ""
	}
	flags.Name = name

	builder := &cliRuntimeBuilder{
		mode: appModeRPC, flags: flags, agentDir: options.AgentDir, launchCWD: options.CWD,
		settingsManager: settings, settingsDiagnostics: codingagent.CollectSettingsDiagnostics(settings),
		trustStore: codingagent.NewProjectTrustStore(options.AgentDir), trustByCWD: map[string]bool{},
		extensionFactories: options.Extensions, session: session,
		stageExtensionSDKs: func() error {
			return stageExtensionSDKsFor(ctx, codingagent.ConfigRoot(), startupSDKLockTimeout)
		},
	}
	input := cliBuildInput{CWD: startup.runtimeCWD}
	build, err := builder.buildResources(ctx, input)
	if err != nil {
		return err
	}
	// runRPCMode owns the build from its session factory on; discardBuild releases one that never got there.
	if err := startup.loadSession(flags); err != nil {
		return builder.discardBuild(build, "startup failed", err)
	}
	input.Manager = startup.manager
	input.Continuing = startup.manager != nil && len(startup.manager.BuildSessionContext().Messages) > 0
	if err := builder.buildSession(ctx, build, input); err != nil {
		return builder.discardBuild(build, "startup failed", err)
	}
	if err := embeddedStartupError(build); err != nil {
		return builder.discardBuild(build, "startup failed", err)
	}
	if err := configureEmbeddedHTTP(build.Services.SettingsManager()); err != nil {
		return builder.discardBuild(build, "startup failed", err)
	}
	resumePath := startup.resumePath
	if startup.forkPath != "" {
		resumePath = startup.forkPath
	}
	code := runRPCMode(ctx, build.Flags, nil, rpcModeResources{
		Builder: builder, Build: build, SessionManager: startup.manager, ResumePath: resumePath,
		Transport: &rpcTransport{in: options.In, out: options.Out, stderr: options.Stderr, exit: func(int) { closeInput(options.In) }},
	})
	if code != 0 {
		return fmt.Errorf("agent session ended with status %d", code)
	}
	return nil
}

// closeInput ends the read of a session that shut itself down, as the exit of its process would.
func closeInput(in io.Reader) {
	if closer, ok := in.(io.Closer); ok {
		_ = closer.Close()
	}
}

// embeddedFlagError reports flags that do not parse or that only a process of its own can serve.
func embeddedFlagError(flags Args) error {
	var problems []string
	for _, diagnostic := range slices.Concat(flags.Diagnostics, validateForkFlags(flags)) {
		if diagnostic.Type == "error" {
			problems = append(problems, diagnostic.Message)
		}
	}
	if flags.SessionIDSet && !isValidSessionID(flags.SessionID) {
		problems = append(problems, fmt.Sprintf("invalid session id %q", flags.SessionID))
	}
	if flags.Listen != "" || flags.Resume || flags.Help || flags.Version || flags.Export != "" || len(flags.FileArgs) > 0 {
		problems = append(problems, "the flags select a command, not an embedded session")
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

// embeddedStartupError is what makes `pig` exit 1 before a mode runs.
func embeddedStartupError(build *cliBuild) error {
	if build.ModelErr != nil {
		return build.ModelErr
	}
	var problems []string
	for _, diagnostic := range build.ExtensionDiagnostics {
		if diagnostic.Type == "error" {
			problems = append(problems, diagnostic.Message)
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

// configureEmbeddedHTTP is configureHTTPDispatcherFromSettings without its change to the process environment.
func configureEmbeddedHTTP(settings *codingagent.SettingsManager) error {
	ai.SetHTTPProxyDefault(settings.GetGlobalSettings().HTTPProxy)
	timeout, err := settings.GetHttpIdleTimeoutMs()
	if err != nil {
		return err
	}
	if err := ai.ConfigureHTTPDispatcher(timeout); err != nil {
		return err
	}
	retry := settings.GetProviderRetrySettings()
	maxRetries := 0
	if retry.MaxRetries != nil {
		maxRetries = *retry.MaxRetries
	}
	return ai.ConfigureProviderRetry(maxRetries, retry.MaxRetryDelayMs)
}
