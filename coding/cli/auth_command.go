package cli

// Mirrors upstream packages/coding-agent/src/cli/auth-command.ts: parsing,
// usage, and argument validation for `pig auth check`, `pig auth
// print-api-key`, and `pig auth print-bearer-token`.

import (
	"github.com/Pi-in-Go/PiG/internal/lazyregexp"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

// AuthCommandKind mirrors upstream AuthCommandKind.
type AuthCommandKind string

const (
	AuthCommandCheck       AuthCommandKind = "check"
	AuthCommandAPIKey      AuthCommandKind = "api_key"
	AuthCommandBearerToken AuthCommandKind = "bearer_token"
)

// AuthCommand mirrors upstream AuthCommand.
type AuthCommand struct {
	Kind        AuthCommandKind
	Args        []string
	JSON        bool
	Credentials bool
	NoRefresh   bool
	// MinExpiryMs is set only by print-bearer-token --min-expiry.
	MinExpiryMs *float64
}

// AuthCommandError is a user-facing auth command failure.
type AuthCommandError struct{ Message string }

var authCommandUsage = map[AuthCommandKind]string{
	AuthCommandCheck:       codingagent.AppName + " auth check --provider <provider> [--json] [--credentials] [--no-refresh]",
	AuthCommandAPIKey:      codingagent.AppName + " auth print-api-key --provider <provider> [--model <model>]",
	AuthCommandBearerToken: codingagent.AppName + " auth print-bearer-token --provider <provider> [--model <model>] [--min-expiry <duration>]",
}

// authCommandHelp is upstream printAuthCommandHelp's text, with PiG's command
// name (D2) where upstream prints the literal `pi`.
const authCommandHelp = `Usage:
  pig auth login <provider> [--api-key] [--no-browser]
  pig auth logout <provider>
  pig auth print-api-key [--provider <provider>] [--model <model>]
  pig auth print-bearer-token [--provider <provider>] [--model <model>] [--min-expiry <duration>]
  pig auth check [--provider <provider>] [--model <model>] [--json] [--credentials] [--no-refresh]

Log in to and out of model providers, print their credentials for external clients, or check that they are ready.
Credentials are stored in ~/.pig/agent/auth.json.

Commands:
  login <provider>        Sign in with an account in the browser, or save an API key, then exit
  logout <provider>       Remove the stored credentials; environment variables and models.json stay
  print-api-key           Print the resolved API key
  print-bearer-token      Print a resolved OAuth bearer token (refreshes if expired)
  check                   Print ready, not_ready, or invalid; exit with 0, 1, or 2

Options for print-api-key, print-bearer-token, and check (at least one is required):
  --provider <provider>   Resolve credentials for a provider
  --model <model>         Resolve credentials from a model

Options for login:
  --api-key               Save an API key instead of signing in with an account
  --no-browser            Do not open a browser; use another sign-in method, e.g. device code

Other options:
  --min-expiry <duration> Minimum remaining token lifetime for print-bearer-token, e.g. 30m or 1h
  --json                  Print the check result as JSON
  --credentials           Emit the credential from check, or include it in JSON output
  --no-refresh            Do not refresh expired OAuth credentials during check`

var minExpiryPattern = lazyregexp.New(`(?i)^(\d+)(ms|s|m|h)$`)

// AuthCommandTarget is the provider/model pair an auth command resolves.
type AuthCommandTarget struct {
	Provider string
	Model    string
}

// authorizationBearerPattern mirrors upstream /^Bearer\s+(.+)$/iu with
// JavaScript's \s and line-terminator-free `.`.
var authorizationBearerPattern = lazyregexp.New(`(?i)^Bearer[\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+([^\n\r\x{2028}\x{2029}]+)$`)
