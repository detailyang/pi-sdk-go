package cli

import (
	"github.com/Pi-in-Go/PiG/coding/piglet/signature"
)

// defaultVerifyRepo is the repository whose release workflow signs PiG's
// provenance attestations.
const defaultVerifyRepo = "Pi-in-Go/PiG"

const verifyUsage = `Usage: pig verify [--json] [--checksums FILE] [--provenance] [--repo OWNER/NAME] [--signer-workflow WORKFLOW] [--packages] [path...]

Verification starts from the SHA-256 of the bytes on disk. A version string,
file name, or download URL proves nothing. Piglet Binary signature blocks are
checked offline against the local Piglet trust and revocation policy.

  (no path)          verify this pig binary
  path               a file is verified by digest; a Piglet file (*.yaml, *.yml)
                     is validated with ` + "`pig piglet validate`" + `, and a Package or
                     extension directory with ` + "`pig install --validate-only`" + `
  --checksums FILE   require each file's digest to match its entry in a SHA256SUMS file
  --provenance       check GitHub build provenance with ` + "`gh attestation verify`" + `,
                     signed by the selected repository workflow
  --repo OWNER/NAME  repository for --provenance (default ` + defaultVerifyRepo + `)
  --signer-workflow WORKFLOW
                     expected GitHub Actions workflow (default
                     OWNER/NAME/.github/workflows/release-candidate.yml)
  --packages         verify installed Packages: npm registry signatures and
                     provenance with ` + "`npm audit signatures`" + `, and each git
                     Package's commit and clean working tree
  --json             print the report as JSON
`

type verifyCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"` // "ok", "failed", or "unavailable"
	Detail string `json:"detail,omitempty"`
}

type verifyTarget struct {
	Path   string        `json:"path"`
	Kind   string        `json:"kind"`
	SHA256 string        `json:"sha256,omitempty"`
	Checks []verifyCheck `json:"checks"`
}

type verifyIdentity struct {
	PigVersion    string `json:"pigVersion"`
	Upstream      string `json:"upstreamPi"`
	Go            string `json:"go"`
	Platform      string `json:"platform"`
	Build         string `json:"build"`
	Revision      string `json:"revision,omitempty"`
	Modified      bool   `json:"modified,omitempty"`
	PigletRelease string `json:"pigletRelease,omitempty"`
}

type verifyReport struct {
	Verified bool           `json:"verified"`
	Identity verifyIdentity `json:"identity"`
	Targets  []verifyTarget `json:"targets"`
}

type verifyOptions struct {
	json           bool
	checksums      string
	provenance     bool
	repo           string
	signerWorkflow string
	packages       bool
	paths          []string
	pigletTrust    signature.Trust
}
