package cli

// pig additive (D18): `pig package publish` is optional sugar over `npm publish`
// for a Package. It validates the Package and the fields the pi-in-go.dev catalog
// reads, shows a dry run by default, and never edits the author's package.json.

import (
	"encoding/json"

	"github.com/Pi-in-Go/PiG/internal/npmpublish"
)

// packageKeyword is the npm keyword that lists a package as a PiG Package. Pi's gallery finds Pi packages by `pi-package`.
const packageKeyword = "pig-package"

const packagePublishUsageLine = "Usage: pig package publish [<dir>] --to npm [--yes|--dry-run] [--tag <dist-tag>] [--access public|restricted] [--otp <code>] [--no-input]"

const packagePublishUsage = packagePublishUsageLine + `

Optional sugar over plain ` + "`npm publish`" + ` for the Package in <dir> (default: the current
directory). PiG validates the Package, checks that package.json has the fields the
pi-in-go.dev catalog reads (name, version, description, and the pig-package keyword),
checks that name@version is free on npm, and shows what npm would publish. Without
--yes it is a dry run. With --yes it runs npm publish in the Package directory, exactly
as you would, so scripts such as prepublishOnly and .npmrc apply. npm does the
authentication, and PiG never reads or stores an npm token. PiG does not edit
package.json.

Plain ` + "`npm publish`" + ` stays the supported way to publish a Package; this command only
adds the checks. Set ` + npmpublish.TrustedPublishingEnv + ` (GitHub Actions with id-token: write) to
publish with provenance and no stored credential.
`

type packagePublishRequest struct {
	dir   string
	flags npmpublish.Flags
}

type publishableManifest struct {
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Description string          `json:"description"`
	Keywords    []string        `json:"keywords"`
	Private     bool            `json:"private"`
	Repository  json.RawMessage `json:"repository"`
}
