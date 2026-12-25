// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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
	"github.com/Pi-in-Go/PiG/tui"
)

// pig additive (D671): Pi is one session per process. This file runs sessions inside a program that hosts many.

// EmbedProcess are the process-wide choices of a program that embeds sessions.
type EmbedProcess struct {
	// ConfigRoot holds the staged extension SDKs, the documentation bundle and the caches.
	ConfigRoot string
	// UsePiDirs selects Pi's project directory (.pi) and variable names.
	UsePiDirs bool
	// AgentDir is the agent directory of every session.
	AgentDir string
	// Terminal describes the terminals of the sessions in place of the process environment: TERM, COLORTERM and the like.
	Terminal map[string]string
	// Uncaught takes a panic of a background goroutine that nothing awaits. Pi ends its process there; without Uncaught so does the program.
	Uncaught func(value any, stack []byte)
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
		if process.AgentDir != "" {
			codingagent.SelectAgentDir(process.AgentDir)
		}
		if process.Terminal != nil {
			tui.SetTerminalEnvironment(process.Terminal)
		}
		if process.Uncaught != nil {
			codingagent.SetUncaughtGoroutineHandler(process.Uncaught)
		}
		enableViews()
		prepareDocsBundle()
		startupRegistrationRefreshReady.Store(true)
	})
}

// EmbeddedSession describes one session of an embedding program.
type EmbeddedSession struct {
	// Args are the command-line flags of the session, as `pig` takes them.
	Args []string
	// CWD is the working directory and AgentDir the agent directory. Both are absolute.
	CWD, AgentDir string
	// Env is the whole environment of the session, as KEY=VALUE entries: its credentials are read from it and its children inherit it.
	Env []string
	// In and Out carry the JSONL protocol of RunEmbeddedRPC. The session ends when In ends.
	In  io.Reader
	Out io.Writer
	// Stderr takes diagnostics; nil discards them.
	Stderr io.Writer
	// Extensions are the program's own extensions.
	Extensions []extension.InlineExtension
	// TTY is the terminal of RunEmbeddedTerminal: the program's side of a pseudo-terminal, which the caller closes afterwards.
	TTY *os.File
	// Resized receives after the terminal's size changed.
	Resized <-chan struct{}
}

// RunEmbeddedRPC serves one `--mode rpc` session until its input ends or ctx is cancelled. It never exits the process, installs no signal handler
// and does not touch the process's standard streams or environment. The shells the session started are gone when it returns. A panic on the session's
// own goroutine is returned as an error.
func RunEmbeddedRPC(ctx context.Context, options EmbeddedSession) (err error) {
	ctx, session, end := beginEmbedded(ctx, &options)
	defer end(&err)
	run, err := startEmbedded(ctx, session, options, appModeRPC)
	if err != nil {
		return err
	}
	resumePath := run.startup.resumePath
	if run.startup.forkPath != "" {
		resumePath = run.startup.forkPath
	}
	code := runRPCMode(ctx, run.build.Flags, nil, rpcModeResources{
		Builder: run.builder, Build: run.build, SessionManager: run.startup.manager, ResumePath: resumePath,
		Transport: &rpcTransport{in: options.In, out: options.Out, stderr: options.Stderr, exit: func(int) { closeInput(options.In) }},
	})
	if code != 0 {
		return fmt.Errorf("agent session ended with status %d", code)
	}
	return nil
}

// RunEmbeddedTerminal runs one interactive session on options.TTY until its user quits, its terminal goes away or ctx is cancelled, which ends it as
// SIGTERM ends `pig`. What RunEmbeddedRPC promises about the process holds here too.
func RunEmbeddedTerminal(ctx context.Context, options EmbeddedSession) (err error) {
	outer := ctx
	// The end of ctx reaches the extensions before their context ends, so the session's own context is not derived from its cancellation.
	ctx, session, end := beginEmbedded(context.WithoutCancel(ctx), &options)
	defer end(&err)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopStarting := context.AfterFunc(outer, cancel)
	defer stopStarting()

	started, err := startEmbedded(ctx, session, options, appModeInteractive)
	if err != nil {
		return err
	}
	autoTrust := ""
	if started.build.Flags.ProjectTrustOverride == nil && !codingagent.HasTrustRequiringProjectResources(started.startup.runtimeCWD) {
		autoTrust = started.startup.runtimeCWD
	}
	run, err := newInteractiveRun(ctx, started.builder, started.build, interactiveStartup{
		Session: started.startup, SessionName: started.name, AutoTrustOnReloadCwd: autoTrust,
		InitialMessages: started.build.Flags.Messages,
		Embedding:       &codingagent.InteractiveEmbedding{TTY: options.TTY, Resized: options.Resized, Stderr: options.Stderr},
	})
	if err != nil {
		return err
	}
	defer run.close()
	if stopStarting() {
		stopRunning := context.AfterFunc(outer, func() {
			tools.KillSessionDetachedChildren(session)
			run.mode.ShutdownFromSignal()
			//portlint:allow ctxbackground Pi's signal shutdown awaits dispose() with no signal (interactive-mode.ts shutdown)
			_ = run.rt.SettleCredentialWrites(context.Background())
			cancel()
		})
		defer stopRunning()
	}
	return run.mode.Run(ctx)
}

// beginEmbedded returns the context of one embedded session and what ends it, which also turns a panic into the session's error.
func beginEmbedded(ctx context.Context, options *EmbeddedSession) (context.Context, *sessionenv.Session, func(*error)) {
	if options.Stderr == nil {
		options.Stderr = io.Discard
	}
	session := sessionenv.New(options.Env)
	// exportOfflineMode for the session's environment.
	offline, _ := session.Lookup("PI_OFFLINE")
	alias, _ := session.Lookup("PIG_OFFLINE")
	if parseArgs(options.Args).Offline || truthyEnvFlag(offline) || truthyEnvFlag(strings.TrimSpace(alias)) {
		session = sessionenv.New(append(session.Environ(), "PI_OFFLINE=1", "PI_SKIP_VERSION_CHECK=1"))
	}
	ctx, cancel := context.WithCancel(sessionenv.With(ctx, session))
	return ctx, session, func(err *error) {
		if value := recover(); value != nil {
			*err = fmt.Errorf("agent session panicked: %v\n%s", value, debug.Stack())
		}
		tools.KillSessionDetachedChildren(session)
		cancel()
	}
}

// embeddedStart is a session built and ready for its mode.
type embeddedStart struct {
	builder *cliRuntimeBuilder
	build   *cliBuild
	startup startupSessionSelection
	name    string
}

func startEmbedded(ctx context.Context, session *sessionenv.Session, options EmbeddedSession, mode appMode) (*embeddedStart, error) {
	flags := parseArgs(options.Args)
	if err := embeddedFlagError(flags); err != nil {
		return nil, err
	}
	if mode == appModeRPC {
		flags.Mode = "rpc"
	}
	if _, _, err := codingagent.RunMigrations(options.CWD, options.AgentDir); err != nil {
		return nil, err
	}
	settings := codingagent.NewSettingsManager(options.CWD, options.AgentDir)
	ai.SetHTTPProxyDefault(settings.GetGlobalSettings().HTTPProxy)
	sessionDir := flags.SessionDir
	if sessionDir == "" {
		var err error
		if sessionDir, err = settings.GetSessionDir(); err != nil {
			return nil, err
		}
	}
	startup, err := resolveStartupSessionSelectionWarning(flags, options.CWD, sessionDir, func(id string) {
		_, _ = fmt.Fprintln(options.Stderr, formatSessionCreationWarning(id, false))
	})
	if err != nil {
		return nil, err
	}
	if startup.missingCWD != nil {
		return nil, startup.missingCWD
	}
	if startup.crossProject != nil {
		return nil, fmt.Errorf("session belongs to another project: %s", startup.crossProject.cwd)
	}
	name, err := sessionNameFromFlags(flags)
	if err != nil {
		return nil, err
	}
	if applied, err := startup.applyName(name); err != nil {
		return nil, fmt.Errorf("set session name: %w", err)
	} else if applied {
		name = ""
	}
	flags.Name = name

	builder := &cliRuntimeBuilder{
		mode: mode, flags: flags, agentDir: options.AgentDir, launchCWD: options.CWD,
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
		return nil, err
	}
	// The mode owns the build from its session factory on; discardBuild releases one that never got there.
	fail := func(err error) (*embeddedStart, error) {
		return nil, builder.discardBuild(build, "startup failed", err)
	}
	if err := startup.loadSession(flags); err != nil {
		return fail(err)
	}
	input.Manager = startup.manager
	input.Continuing = startup.manager != nil && len(startup.manager.BuildSessionContext().Messages) > 0
	if err := builder.buildSession(ctx, build, input); err != nil {
		return fail(err)
	}
	if err := embeddedStartupError(build); err != nil {
		return fail(err)
	}
	if err := configureEmbeddedHTTP(build.Services.SettingsManager()); err != nil {
		return fail(err)
	}
	return &embeddedStart{builder: builder, build: build, startup: startup, name: name}, nil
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
