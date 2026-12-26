package cli

const (
	legacySDKModulePath  = "github.com/MichaelKinsy/PiG/extensions/sdk"
	currentSDKModulePath = "github.com/Pi-in-Go/PiG/extensions/sdk"
)

// doctorSDKMigrationResult records legacy MichaelKinsy/PiG Go extension SDK references found or rewritten.
type doctorSDKMigrationResult struct {
	ScannedRoots []string
	FoundFiles   []string
	FixedFiles   []string
}
