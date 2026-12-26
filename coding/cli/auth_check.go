package cli

// Mirrors upstream packages/coding-agent/src/cli/auth-check.ts.

import (
	"github.com/Pi-in-Go/PiG/ai"
)

// AuthCheckStatus mirrors upstream AuthCheckStatus.
type AuthCheckStatus string

const (
	AuthCheckReady    AuthCheckStatus = "ready"
	AuthCheckNotReady AuthCheckStatus = "not_ready"
	AuthCheckInvalid  AuthCheckStatus = "invalid"
)

// AuthCheckReason mirrors upstream AuthCheckReason.
type AuthCheckReason string

const (
	AuthCheckProviderNotFound         AuthCheckReason = "provider_not_found"
	AuthCheckCredentialsNotConfigured AuthCheckReason = "credentials_not_configured"
	AuthCheckCredentialNotAvailable   AuthCheckReason = "credential_not_available"
	AuthCheckInvalidState             AuthCheckReason = "invalid_state"
)

// AuthCheckResult mirrors upstream AuthCheckResult; JSON field order matches
// the upstream object literals.
type AuthCheckResult struct {
	Status   AuthCheckStatus   `json:"status"`
	Provider string            `json:"provider"`
	Reason   AuthCheckReason   `json:"reason,omitempty"`
	AuthType ai.CredentialType `json:"authType,omitempty"`
}
