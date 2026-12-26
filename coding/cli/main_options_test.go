package cli

import (
	"context"

	"github.com/Pi-in-Go/PiG/coding/extension"
)

// embeddedMainEnv makes the test binary a program that embeds the command line through Main.
const embeddedMainEnv = "PIG_TEST_EMBEDDED_MAIN"

// embeddedTrustEnv makes the test binary a program whose own extension decides project trust.
const embeddedTrustEnv = "PIG_TEST_EMBEDDED_TRUST"

// embeddedPackageTrustEnv makes the test binary a program whose own extension decides project trust for a package command.
const embeddedPackageTrustEnv = "PIG_TEST_EMBEDDED_PACKAGE_TRUST"

// embeddedFailingLogEnv makes the test binary a program whose own extension appends a line to the named file and fails.
const embeddedFailingLogEnv = "PIG_TEST_EMBEDDED_FAILING_LOG"

// trustingFactory is an extension that answers "yes" to project_trust.
func trustingFactory(api extension.API) error {
	api.OnProjectTrust(func(context.Context, extension.ProjectTrustEvent, extension.ProjectTrustContext) (extension.ProjectTrustEventResult, error) {
		return extension.ProjectTrustEventResult{Trusted: extension.ProjectTrustYes}, nil
	})
	return nil
}

func embeddedCommand(name string) extension.ExtensionFactory {
	return func(api extension.API) error {
		api.RegisterCommand(name, extension.CommandOptions{Description: name + " from the embedding program", Handler: func(context.Context, string) error { return nil }})
		return nil
	}
}

// embeddedNoBuiltinsEnv makes the embedding program one whose build strips every built-in extension (D92).
const embeddedNoBuiltinsEnv = "PIG_TEST_EMBEDDED_NO_BUILTINS"

// embeddedCommandsLogEnv makes the test binary a program whose own extension writes the command names pi.getCommands() lists at session_start to the named file.
const embeddedCommandsLogEnv = "PIG_TEST_EMBEDDED_COMMANDS_LOG"
