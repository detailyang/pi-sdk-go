// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/codingagent/tools"
	"github.com/Pi-in-Go/PiG/internal/configroot"
	"github.com/Pi-in-Go/PiG/internal/crash"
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
	// Uncaught takes a panic of a goroutine that belongs to no running session. Pi ends its process there; without Uncaught so does the program, except
	// for a goroutine that an ended session left behind.
	Uncaught func(value any, stack []byte)
}

var embedOnce sync.Once

// SessionCrash is the error of a session that a panic ended. Its transcript holds what was written before the panic, and a new run of the same
// session goes on from there.
type SessionCrash = crash.Error

// embedCrashGrace bounds how long a session that panicked may take to clean up. What it left locked can make that hang, and a goroutine cannot be
// killed, so the rest is abandoned: it can no longer write to the transcript, and its child processes are killed.
const embedCrashGrace = 5 * time.Second // pig additive (D671): Pi ends with its process, so it has no such wait.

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
			crash.SetHandler(func(e *crash.Error) { process.Uncaught(e.Value, e.Stack) })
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
	// Crashed, if set, is called when a panic ends the session, before its work is cancelled. From then on RunEmbeddedRPC writes nothing to Out, as a
	// process that crashed would not, but Extensions still see the cancelled work settle as aborted. It must return at once: the goroutine that
	// panicked calls it and may hold a lock of the session.
	Crashed func(error)
	// Extensions are the program's own extensions.
	Extensions []extension.InlineExtension
	// TTY is the terminal of RunEmbeddedTerminal: the program's side of a pseudo-terminal, which the caller closes afterwards.
	TTY *os.File
	// Resized receives after the terminal's size changed.
	Resized <-chan struct{}
}

// RunEmbeddedRPC serves one `--mode rpc` session until its input ends or ctx is cancelled. It never exits the process, installs no signal handler
// and does not touch the process's standard streams or environment. The processes the session started are gone when it returns. A panic on any
// goroutine of the session ends it and is returned as a [SessionCrash].
func RunEmbeddedRPC(ctx context.Context, options EmbeddedSession) error {
	return runEmbedded(ctx, options, serveEmbeddedRPC)
}

func serveEmbeddedRPC(ctx context.Context, session *sessionenv.Session, options EmbeddedSession) error {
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
func RunEmbeddedTerminal(ctx context.Context, options EmbeddedSession) error {
	outer := ctx
	// The end of ctx reaches the extensions before their context ends, so the session's own context is not derived from its cancellation.
	return runEmbedded(context.WithoutCancel(ctx), options, func(ctx context.Context, session *sessionenv.Session, options EmbeddedSession) error {
		return serveEmbeddedTerminal(ctx, outer, session, options)
	})
}

func serveEmbeddedTerminal(ctx, outer context.Context, session *sessionenv.Session, options EmbeddedSession) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopStarting := crash.ContextAfterFunc(outer, cancel)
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
		stopRunning := crash.ContextAfterFunc(outer, func() {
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

// runEmbedded runs one session in a crash scope of its own and returns when it has ended.
func runEmbedded(ctx context.Context, options EmbeddedSession, serve func(context.Context, *sessionenv.Session, EmbeddedSession) error) error {
	if options.Stderr == nil {
		options.Stderr = io.Discard
	}
	session := embeddedEnvironment(options)
	ctx, cancel := context.WithCancel(sessionenv.With(ctx, session))
	defer cancel()
	scope := crash.NewScope(func(e *crash.Error) {
		defer cancel()
		if options.Crashed != nil {
			options.Crashed(e)
		}
	})
	options.Out = &crashedOutput{w: options.Out, scope: scope}
	done := make(chan error, 1)
	go scope.Do(func() { //portlint:allow golifetime runEmbedded waits for it, and gives up only on a session that panicked
		var err error
		defer func() { done <- err }()
		defer crash.Recover()
		err = serve(ctx, session, options)
	})
	var err error
	select {
	case err = <-done:
	case <-scope.Crashed():
		grace := time.NewTimer(embedCrashGrace)
		defer grace.Stop()
		select {
		case <-done:
		case <-grace.C:
		}
	}
	scope.End()
	tools.KillSessionDetachedChildren(session)
	if crashed := scope.Err(); crashed != nil {
		return fmt.Errorf("agent session crashed: %w", crashed)
	}
	return err
}

// crashedOutput drops what a session writes after it crashed: its cancelled run would read as aborted by the user.
type crashedOutput struct {
	w     io.Writer
	scope *crash.Scope
}

func (o *crashedOutput) Write(p []byte) (int, error) {
	if o.scope.Err() != nil {
		return len(p), nil
	}
	return o.w.Write(p)
}

// embeddedEnvironment is the environment of the session, with exportOfflineMode applied to it.
func embeddedEnvironment(options EmbeddedSession) *sessionenv.Session {
	session := sessionenv.New(options.Env)
	offline, _ := session.Lookup("PI_OFFLINE")
	alias, _ := session.Lookup("PIG_OFFLINE")
	if parseArgs(options.Args).Offline || truthyEnvFlag(offline) || truthyEnvFlag(strings.TrimSpace(alias)) {
		session = sessionenv.New(append(session.Environ(), "PI_OFFLINE=1", "PI_SKIP_VERSION_CHECK=1"))
	}
	return session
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

// InjectSessionFault makes the engine's own goroutines that pick accepts panic as they end, until the returned call, so that an embedding program can
// test what a crashed session does to it. pick gets the function that started the goroutine, such as "ai.LazyStream.func1.1". It panics outside a test.
func InjectSessionFault(pick func(site string) bool) (restore func()) {
	return crash.SetFault(func(site string) bool { return crash.Current() != nil && pick(site) })
}
