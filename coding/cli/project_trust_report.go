package cli

// Project trust states `pig status` and `pig diagnose` report.
const (
	projectTrustTrusted     = "trusted"
	projectTrustUntrusted   = "untrusted"
	projectTrustNotRequired = "not required"
)

// projectTrustReport is the trust decision a non-interactive run makes for the working directory.
//
// pig additive (D41): status and diagnose show whether project settings and resources apply.
type projectTrustReport struct {
	// State is projectTrustTrusted, projectTrustUntrusted or projectTrustNotRequired.
	State string `json:"state"`
	// Reason names what decided it.
	Reason string `json:"reason"`
	// Error is the failure that stopped the decision, which leaves the project untrusted.
	Error string `json:"error,omitempty"`
}
