package cli

import (
	"context"
	"fmt"
	"slices"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
	"github.com/Pi-in-Go/PiG/coding/extension/pigsdk"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/frontendpack"
	"github.com/Pi-in-Go/PiG/internal/packagemanager"
	"github.com/Pi-in-Go/PiG/tui"
)

// interactiveStartup is what the start of an interactive run decided besides the build.
type interactiveStartup struct {
	Session               startupSessionSelection
	SessionName           string
	MigratedProviders     []string
	AutoTrustOnReloadCwd  string
	InitialMessage        string
	InitialImages         []ai.ImageContent
	InitialMessages       []string
	LoginOperationalLines []string
	ShowBanner            bool
	ProgramResumeToken    string
	StopPiShim            func()
	// OnExtensions, when set, receives the call that ends the run's extension processes, before any starts for it.
	OnExtensions func(terminate func())
	// Embedding runs the mode inside a program that owns the process (pig additive (D671)).
	Embedding *codingagent.InteractiveEmbedding
}

// interactiveRun is a constructed interactive mode and the runtime it drives.
type interactiveRun struct {
	mode    *codingagent.InteractiveMode
	rt      *coding.Runtime
	closers []func()
}

// close releases the run, the last acquired first.
func (r *interactiveRun) close() {
	for _, closer := range slices.Backward(r.closers) {
		closer()
	}
	r.closers = nil
}

// newInteractiveRun creates the Session runtime of build and the interactive mode that drives it.
func newInteractiveRun(ctx context.Context, builder *cliRuntimeBuilder, build *cliBuild, startup interactiveStartup) (*interactiveRun, error) {
	run := &interactiveRun{}
	fail := func(err error) (*interactiveRun, error) {
		run.close()
		return nil, err
	}
	flags, activePiglet := build.Flags, builder.activePiglet
	cwd, agentDir, sessionDir := startup.Session.runtimeCWD, builder.agentDir, startup.Session.sessionDir
	resumePath, forkPath := startup.Session.resumePath, startup.Session.forkPath
	services := build.Services
	settings := build.Settings
	model, noModelWarning := build.Model, build.ModelFallbackMessage
	subprocHost, subprocBridge := build.Host, build.Bridge
	projectTrusted := build.ProjectTrusted
	skillDefs := build.skills()
	slr := build.SkillLoad
	promptPaths, themePaths, skillInputs := build.PromptPaths, build.ThemePaths, build.SkillInputs
	skillScopes := build.SkillScopes
	resourceFlags := build.ResourceFlags
	startupSourceResolver := build.SourceResolver
	reloadBuiltinExtensions, builtinExts := build.ReloadBuiltinExtensions, build.BuiltinExtensions
	explicitBuiltins := build.ExplicitBuiltinPaths
	agentToolNames := build.AgentToolNames
	allowed, activeBuiltin, excludedTools, skipBuiltinTools := build.Allowed, build.ActiveBuiltin, build.ExcludedTools, build.SkipBuiltinTools
	projectCtxFiles, resolvedPrompts := build.ContextFiles, build.ResolvedPrompts
	systemPrompt, systemPromptOptions := build.SystemPrompt, build.SystemPromptOptions
	// No agent-defined beforeToolCall hooks: agent persona system is
	// a pig-extension concern, not built into core.
	var beforeToolCall []agent.BeforeToolCallHook
	settingsManager := services.SettingsManager()

	// Create or reopen the Session with the resolved CLI thinking override before binding interactive presentation.
	startOpts := startup.Session.startOptions(flags)
	interactiveInputs := builder.interactiveInputs(build, startOpts)
	// The first construction carries the model fallback message startup resolved; its diagnostics are the build's (cliSessionInputs.Diagnostics).
	interactiveInputs.ModelFallbackMessage = noModelWarning
	sessionFactory := newCLISessionFactory(ctx, interactiveInputs, build, func(ctx context.Context, options coding.CreateAgentSessionRuntimeOptions) (cliSessionInputs, *cliBuild, error) {
		next, err := builder.rebuild(ctx, options)
		if err != nil {
			return cliSessionInputs{}, nil, err
		}
		return builder.interactiveInputs(next, coding.SessionStartOptions{}), next, nil
	})
	run.closers = append(run.closers, sessionFactory.Close)
	if startup.OnExtensions != nil {
		startup.OnExtensions(sessionFactory.TerminateProcesses)
	}
	trace.Mark("pre-session")
	startManager, err := coding.SessionManagerFor(services, interactiveInputs.Start)
	if err != nil {
		return fail(fmt.Errorf("construct session: %w", err))
	}
	// upstream: main.ts:707-714 names a new Session on its manager before createAgentSessionRuntime records the start model and thinking level (sdk.ts:453-458); initial metadata emits no session_info_changed.
	if startup.SessionName != "" {
		if _, err := startManager.AppendSessionInfo(startup.SessionName); err != nil {
			return fail(fmt.Errorf("set session name: %w", err))
		}
	}
	rt, err := coding.CreateAgentSessionRuntime(ctx, sessionFactory.Factory(), coding.CreateAgentSessionRuntimeOptions{
		CWD: cwd, AgentDir: agentDir, SessionManager: startManager,
	})
	if err != nil {
		return fail(fmt.Errorf("construct session: %w", err))
	}
	run.rt = rt
	run.closers = append(run.closers, func() { _ = rt.Close() })
	codingSess := rt.Session()
	trace.Mark("session-created")
	displayResumePath := resumePath
	if forkPath != "" {
		displayResumePath = forkPath
	}
	requestAuthRuntime, err := codingagent.NewRequestAuthRuntime(ctx, codingagent.RequestAuthRuntimeOptions{
		Credentials: services.Auth(),
		AgentDir:    agentDir,
	})
	if err != nil {
		return fail(fmt.Errorf("construct request auth runtime: %w", err))
	}
	interactiveRegistryAllowed, _ := toolRegistryFilters(flags)
	iopts := codingagent.InteractiveModeOptions{
		ContextUsage: func() (*int, int) {
			usage := rt.Session().ContextUsage()
			if usage == nil {
				return nil, 0
			}
			return usage.Tokens, usage.ContextWindow
		},
		ContextUsageDetail: func() (*int, *int, int) {
			usage, promptTokens := rt.Session().ContextUsageDetail()
			if usage == nil {
				return nil, nil, 0
			}
			return usage.Tokens, promptTokens, usage.ContextWindow
		},
		CWD:                    cwd,
		AgentDir:               agentDir,
		SessionDir:             sessionDir,
		Model:                  model,
		ModelFallbackMessage:   noModelFallbackMessage(codingSess, rt.ModelFallbackMessage()),
		MigratedProviders:      startup.MigratedProviders,
		AutoTrustOnReloadCwd:   startup.AutoTrustOnReloadCwd,
		StartupDiagnostics:     rt.TakeUnreportedDiagnostics(),
		Settings:               settings,
		SettingsManager:        settingsManager,
		SystemPrompt:           systemPrompt,
		SystemPromptOptions:    systemPromptOptions,
		AllowedTools:           allowed,
		ToolRegistryAllowed:    interactiveRegistryAllowed,
		ActiveBuiltinTools:     activeBuiltin,
		InitialActiveToolNames: build.InitialActiveToolNames,
		ExcludedTools:          excludedTools,
		NoBuiltinTools:         skipBuiltinTools,
		PromptPaths:            promptPaths,
		CLIPromptTemplatePaths: additionalPromptTemplatePaths(resourceFlags),
		ThemePaths:             themePaths,
		BundledThemes:          pigletBundledThemes(activePiglet),
		KeybindingDefaults:     pigletKeybindingDefaults(activePiglet),
		NoPromptTemplates:      flags.NoPromptTemplates,
		NoThemes:               flags.NoThemes,
		UnknownFlags:           build.ExtensionFlagValues,
		BeforeToolCall:         beforeToolCall,
		InitialMessage:         startup.InitialMessage,
		InitialImages:          startup.InitialImages,
		InitialMessages:        startup.InitialMessages,
		AppVersion:             UpstreamPackageVersion,
		// A frame comes due between the stream's wake-ups; the runtime's timer would draw it up to a millisecond late (codingagent kernelFrameTimer).
		KernelFrameDeadline: true,
		// pig additive (D91): a Piglet Binary's fused frontend member.
		// pig additive (D202): an overlay that removes the frontend slot starts the Binary without it.
		Frontend: frontendpack.SelectedIf(!overlayRemovedFrontend(activePiglet)),
		PackageUpdateChecker: func() []string {
			updates := packagemanager.NewPackageManager(packagemanager.PackageManagerOptions{CWD: cwd, SettingsManager: services.SettingsManager()}).CheckForAvailableUpdates()
			names := make([]string, 0, len(updates))
			for _, u := range updates {
				names = append(names, u.DisplayName)
			}
			return names
		},
		// pig divergence (D39): standalone-binary self-update notice at startup.
		// pig additive (D92): self-update is a shim a Piglet Binary can compile out; nil there.
		BinaryUpdateChecker:        binaryUpdateChecker(),
		ResourceSourceInfoProvider: resourceSourceInfoProvider(cwd, agentDir, services.SettingsManager(), flags, startupSourceResolver.Resolve),
		ReloadResourceProvider:     reloadResourceSnapshotProvider(cwd, agentDir, services.SettingsManager(), resourceFlags, skillScopes),
		ExtensionWarnings:          build.ExtensionWarnings,
		Verbose:                    flags.Verbose,
		Skills:                     skillDefs,
		SkillDiagnostics:           slr.Diagnostics,
		RebuildSystemPrompt:        systemPromptRebuilder(cwd, agentDir, projectTrusted, flags, agentToolNames),
		BridgeExtensionTools:       coding.BridgeNewRunnerTools,
		SkillPaths:                 skillInputs,
		LoadSkills:                 pigletSkillLoader(activePiglet, cwd, agentDir),
		NoSkills:                   flags.NoSkills,
		ContextFiles:               projectCtxFiles,
		ContextFilesTrustedOnly:    flags.ContextFilesTrustedOnly,
		SystemPromptSourcePaths:    resolvedPrompts.sourcePaths,
		SessionHandle:              codingSess,
		ResumePath:                 displayResumePath,
		ModelBuilder: func(spec string) (*ai.Model, error) {
			return coding.BuildModel(spec, services)
		},
		DefaultModelPerProvider: codingagent.DefaultModelPerProvider(),
		ModelBinder:             codingSess.ModelRuntime().BindModelObject,
		ModelLookup:             codingSess.ModelRuntime().GetModel,
		ModelCatalog:            codingSess.ModelRuntime().GetModels,
		ModelClassify:           codingSess.ModelRuntime().Classify,
		ModelGenerateImages:     codingSess.ModelRuntime().GenerateImages,
		RequestAuthRuntime:      requestAuthRuntime,
		ModelRegistry:           services.Registry().ModelRegistry,
		ExtensionRunner:         codingSess.ExtensionRunner(),
		ExtensionContext:        rt.ExtensionContext(),
		ReplacementResources: func(session codingagent.InteractiveSessionHandle) codingagent.InteractiveReplacement {
			current := session.(*coding.Session)
			next, _ := sessionFactory.StateFor(current)
			auth, err := codingagent.NewRequestAuthRuntime(ctx, codingagent.RequestAuthRuntimeOptions{Credentials: next.Services.Auth(), AgentDir: agentDir})
			if err != nil {
				auth = requestAuthRuntime
			}
			return builder.interactiveReplacement(next, current, auth)
		},
		BuiltinExtensions:       builtinExts,
		ExplicitBuiltinPaths:    explicitBuiltins,
		ReloadBuiltinExtensions: reloadBuiltinExtensions,
		OfflineMode:             packagemanager.IsOfflineModeEnabled(),
		StartupMark:             trace.Mark,
		LoginHeaderOptions: codingagent.LoginHeaderOptions{
			OperationalLines: startup.LoginOperationalLines,
			TrueColor:        tui.SupportsTrueColor(),
		},
		LoginVisible: startup.ShowBanner,
	}
	// pig-specific: wire subprocess extensions after struct init.
	// Must check concrete pointer before assigning to interface fields
	// to avoid typed-nil interface trap: a nil *subprocess.UIBridge
	// assigned to SubprocessUIBridge interface is non-nil (Go semantics),
	// causing panic on SetInvalidate call.
	if subprocBridge != nil {
		iopts.SubprocessUIBridge = subprocBridge
	}
	iopts.TerminalViewClient = flags.TerminalViewClient
	iopts.ViewEndpoint = flags.ViewEndpoint
	if subprocHost != nil {
		iopts.SubprocessHost = subprocHost
		// /reload recompiles these, and it is the command reached for after
		// rebuilding pig, so stage the embedded SDKs first for the same reason
		// startup does.
		iopts.StageExtensionSDKs = func() error {
			return pigsdk.EnsureSynced(codingagent.ConfigRoot())
		}
	}
	// Pi main.ts:943-944 forwards parsed.tuiMode and parsed.useTheme, including an empty theme name.
	iopts.TuiMode = flags.TuiMode
	iopts.InitialThemeSetting = flags.UseTheme
	iopts.ProgramResumeToken = startup.ProgramResumeToken
	iopts.ProgramResumeFlags = flags.ResumeFlags
	if name := currentPigletBinary().Name(); name != "" {
		iopts.ResumeProgramName = name
	}
	iopts.TerminateExtensionProcesses = sessionFactory.TerminateProcesses
	if startup.StopPiShim != nil {
		// pig additive (D670): terminal loss, a signal or an off-loop crash can exit inside the TUI, bypassing Main's exit hook.
		iopts.TerminateExtensionProcesses = func() {
			sessionFactory.TerminateProcesses()
			startup.StopPiShim()
		}
	}
	iopts.Embedding = startup.Embedding
	run.mode = codingagent.NewInteractiveMode(interactiveRuntime{rt: rt, embedded: startup.Embedding != nil}, iopts)
	return run, nil
}
