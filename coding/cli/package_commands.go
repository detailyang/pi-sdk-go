package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Pi-in-Go/PiG/coding/extension/installresolver"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/packagemanager"
)

type packageCommand string

const (
	packageInstall packageCommand = "install"
	packageRemove  packageCommand = "remove"
	packageUpdate  packageCommand = "update"
	packageList    packageCommand = "list"
)

type packageCLIOptions struct {
	command              packageCommand
	source               string
	sources              []string
	local                bool
	projectTrustOverride *bool
	allPackages          bool // pig update --all: self-update plus every configured package
	extensionsOnly       bool // pig update --extensions: update every package, not pig itself
	selfOnly             bool
	modelsOnly           bool
	extensionSource      string
	force                bool
	validateOnly         bool
	jsonOutput           bool
	help                 bool
	invalidOption        string
	missingValue         string
	invalidArgument      string
	conflict             string
	// showExtensionsSkippedNote marks a bare `pig update`, which updates pig only.
	showExtensionsSkippedNote bool
}

func init() {
	// pig additive (D18): Piglets materialize Package/direct sources through
	// the core installer without mutating Package settings.
	installresolver.SetMaterializer(func(cwd, source, scope string, options installresolver.MaterializeOptions, stdout, _ io.Writer) (string, error) {
		local := scope == "project"
		if scope != "user" && scope != "project" {
			return "", fmt.Errorf("unknown package materialization scope %q", scope)
		}
		sm, err := createPackageCommandSettings(context.Background(), cwd, codingagent.AgentDir(), &packageCLIOptions{command: packageInstall})
		if err != nil {
			return "", err
		}
		if local && !sm.IsProjectTrusted() {
			return "", errors.New("Project is not trusted; refusing to access project package storage")
		}
		source = strings.TrimSpace(source)
		// pig additive (D194): Piglet resolution installs Packages without running lifecycle scripts unless the user opts in.
		var installOptions []packagemanager.InstallOption
		if !options.AllowInstallScripts {
			installOptions = append(installOptions, packagemanager.WithIgnoreScripts())
		}
		kind := packagemanager.DetectSourceKind(source)
		switch kind {
		case "local":
			root, err := packagemanager.ResolveInputPackageSourceRoot(cwd, sm.AgentDir(), sm, source)
			if err != nil {
				return "", err
			}
			if _, err := os.Stat(root); err != nil {
				return "", fmt.Errorf("Path does not exist: %s", root)
			}
			return root, nil
		case "npm":
			_, _ = fmt.Fprintf(stdout, "[%s] fetching %s\n", scope, source)
			// pig additive (D194): npm reinstalls a Package whose --prefix runs through a symbolic link, which would
			// drop the files an opted-in install built, so the install root is the real path.
			if err := packagemanager.InstallManagedNPM(canonicalExistingPrefix(cwd), canonicalExistingPrefix(sm.AgentDir()), sm, source, local, installOptions...); err != nil {
				return "", err
			}
		case "git":
			_, _ = fmt.Fprintf(stdout, "[%s] fetching %s\n", scope, source)
			if err := packagemanager.InstallManagedGit(cwd, sm.AgentDir(), sm, source, local, installOptions...); err != nil {
				return "", err
			}
		default:
			return "", fmt.Errorf("unsupported package source: %s", source)
		}
		return packagemanager.SourceRootForResources(cwd, sm.AgentDir(), sm, source, local)
	})
	installresolver.SetInstaller(func(cwd, source, scope string, stdout, stderr io.Writer) error {
		sm, err := createPackageCommandSettings(context.Background(), cwd, codingagent.AgentDir(), &packageCLIOptions{command: packageInstall})
		if err != nil {
			return err
		}
		local := scope == "project"
		return packageManagerFor(cwd, sm, packageProgressPrinter(stdout)).InstallAndPersist(source, local)
	})
}

// packageManagerFor is `new DefaultPackageManager({ cwd, agentDir, settingsManager })` with the progress callback the command prints through.
func packageManagerFor(cwd string, sm *codingagent.SettingsManager, progress packagemanager.ProgressCallback) *packagemanager.PackageManager {
	manager := packagemanager.NewPackageManager(packagemanager.PackageManagerOptions{CWD: cwd, SettingsManager: sm})
	manager.SetProgressCallback(progress)
	return manager
}

// canonicalExistingPrefix resolves the symbolic links of the longest existing prefix of path and keeps the rest as
// written, so a directory that is not created yet still gets the real path of its parent.
func canonicalExistingPrefix(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	rest := ""
	for current := absolute; ; {
		if real, err := filepath.EvalSymlinks(current); err == nil {
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return absolute
		}
		rest = filepath.Join(filepath.Base(current), rest)
		current = parent
	}
}
