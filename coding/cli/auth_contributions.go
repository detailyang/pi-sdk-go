package cli

import (
	"context"

	"github.com/Pi-in-Go/PiG/coding/extension/host/cellpack"
	"github.com/Pi-in-Go/PiG/coding/extension/host/subprocess"
)

type authContribution struct {
	ID             string
	Name           string
	CallbackServer bool
	Extension      string
}

type authInspectionDiagnostic struct {
	Extension string `json:"extension"`
	Error     string `json:"error"`
}

type duplicateAuthTargetError struct{ message string }

type authContributionRegistry struct {
	cwd           string
	targets       map[string]authContribution
	diagnostics   []authInspectionDiagnostic
	owners        map[string]string
	configs       map[string]subprocess.ExtConfig
	embedded      map[string]struct{}
	embeddedCells []cellpack.LoadedCell
	loaded        map[string]struct{}
	host          *subprocess.Host
	ctx           context.Context
	cancel        context.CancelFunc
}

type authRegistrationProjection struct {
	ConfigDigest   string             `json:"configDigest"`
	ArtifactDigest string             `json:"artifactDigest"`
	Providers      []authContribution `json:"providers"`
}

const authRegistrationProjectionFile = "auth-registration.json"
