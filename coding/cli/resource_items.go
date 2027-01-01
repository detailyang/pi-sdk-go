package cli

import (
	"path/filepath"
	"slices"

	extsource "github.com/Pi-in-Go/PiG/coding/extension/source"
	"github.com/Pi-in-Go/PiG/coding/packagecontent"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/packagemanager"
	"github.com/Pi-in-Go/PiG/internal/pigstrip"
	"github.com/Pi-in-Go/PiG/tui"
)

// collectConfigResourceItemsIn is collectConfigResourceItems with the ancestor .agents/skills directories of scan, which must be
// of cwd.
func collectConfigResourceItemsIn(scan *codingagent.AgentsSkillScan, cwd, agentDir string, sm *codingagent.SettingsManager, resolvers ...extsource.ResolveFunc) ([]tui.ResourceItem, error) {
	// package-manager-cli.ts:842-850 runs packageManager.resolve(), which throws for an invalid settings file: URL.
	if err := validateConfiguredResourceEntries(cwd, agentDir, sm, sm.IsProjectTrusted()); err != nil {
		return nil, err
	}
	return collectConfigResourceItemsValidatedIn(scan, cwd, agentDir, sm, resolvers...)
}

// collectConfigResourceItemsValidatedIn is collectConfigResourceItemsIn after validateConfiguredResourceEntries has already succeeded for sm.
func collectConfigResourceItemsValidatedIn(scan *codingagent.AgentsSkillScan, cwd, agentDir string, sm *codingagent.SettingsManager, resolvers ...extsource.ResolveFunc) ([]tui.ResourceItem, error) {
	global := sm.GetGlobalSettings()
	project := sm.GetProjectSettings()
	items := make([]tui.ResourceItem, 0)
	seen := make(map[string]struct{})
	addItem := func(item tui.ResourceItem) {
		key := string(item.ResourceType) + ":" + item.Path
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		items = append(items, item)
	}

	projectBase, projectResourcesEnabled := codingagent.ProjectConfigDir(cwd), sm.IsProjectTrusted()
	userBase := agentDir

	appendTopLevel := func(entries []string, scope, source, baseDir, kind string, autoPaths []string) {
		if len(entries) == 0 && len(autoPaths) == 0 {
			return
		}
		resourceType := tui.ResourceType(kind)
		plain, patterns := splitResourcePatterns(entries)
		if source != "local" {
			plain = nil
		}
		resolved := make([]string, 0, len(plain))
		for _, entry := range plain {
			resolved = append(resolved, resolveSettingsPath(baseDir, entry))
		}
		collected := collectResourceFilesFromPaths(resolved, kind)
		enabledPaths := applyResourcePatterns(collected, patterns, baseDir, kind)
		for _, path := range collected {
			addItem(tui.ResourceItem{
				Path:         path,
				Enabled:      slices.Contains(enabledPaths, path),
				ResourceType: resourceType,
				Scope:        scope,
				Origin:       "top-level",
				Source:       source,
				BaseDir:      baseDir,
			})
		}
		for _, path := range autoPaths {
			addItem(tui.ResourceItem{
				Path:         path,
				Enabled:      isEnabledByOverrides(path, entries, baseDir, kind),
				ResourceType: resourceType,
				Scope:        scope,
				Origin:       "top-level",
				Source:       source,
				BaseDir:      baseDir,
			})
		}
	}

	if projectResourcesEnabled {
		appendTopLevel(project.Extensions, "project", "local", projectBase, "extensions", nil)
		appendTopLevel(project.Skills, "project", "local", projectBase, "skills", nil)
		appendTopLevel(project.Prompts, "project", "local", projectBase, "prompts", nil)
		appendTopLevel(project.Themes, "project", "local", projectBase, "themes", nil)
	}
	appendTopLevel(global.Extensions, "user", "local", userBase, "extensions", nil)
	appendTopLevel(global.Skills, "user", "local", userBase, "skills", nil)
	appendTopLevel(global.Prompts, "user", "local", userBase, "prompts", nil)
	appendTopLevel(global.Themes, "user", "local", userBase, "themes", nil)

	home, err := packageManagerHomeDir()
	if err != nil {
		return nil, err
	}
	userAgentsSkills := filepath.Join(home, ".agents", "skills")
	if projectResourcesEnabled {
		appendTopLevel(project.Extensions, "project", "auto", projectBase, "extensions", scan.AutoDiscovered(filepath.Join(projectBase, "extensions"), packagecontent.Extensions))
		appendTopLevel(project.Skills, "project", "auto", projectBase, "skills", scan.AutoDiscovered(filepath.Join(projectBase, "skills"), packagecontent.Skills))
		// Pi collects the ancestor .agents/skills directories only for a trusted project (package-manager.ts collectAncestorAgentsSkillDirs).
		for _, dir := range scan.Dirs() {
			appendTopLevel(project.Skills, "project", "auto", filepath.Dir(dir.Dir), "skills", dir.Skills)
		}
		appendTopLevel(project.Prompts, "project", "auto", projectBase, "prompts", scan.AutoDiscovered(filepath.Join(projectBase, "prompts"), packagecontent.Prompts))
		appendTopLevel(project.Themes, "project", "auto", projectBase, "themes", scan.AutoDiscovered(filepath.Join(projectBase, "themes"), packagecontent.Themes))
	}
	appendTopLevel(global.Extensions, "user", "auto", userBase, "extensions", scan.AutoDiscovered(filepath.Join(userBase, "extensions"), packagecontent.Extensions))
	appendTopLevel(global.Skills, "user", "auto", userBase, "skills", scan.AutoDiscovered(filepath.Join(userBase, "skills"), packagecontent.Skills))
	appendTopLevel(global.Skills, "user", "auto", filepath.Dir(userAgentsSkills), "skills", scan.AgentSkillDirs(userAgentsSkills))
	appendTopLevel(global.Prompts, "user", "auto", userBase, "prompts", scan.AutoDiscovered(filepath.Join(userBase, "prompts"), packagecontent.Prompts))
	appendTopLevel(global.Themes, "user", "auto", userBase, "themes", scan.AutoDiscovered(filepath.Join(userBase, "themes"), packagecontent.Themes))

	pkgItems, err := packagemanager.CollectResolvedPackageResourceItems(cwd, sm.AgentDir(), sm, nil, true, resolvers...)
	if err != nil {
		return nil, err
	}
	for _, item := range pkgItems {
		addItem(item)
	}
	// pig additive (D92): a stripped skills, prompt-templates or themes feature lists no resource of its type.
	items = slices.DeleteFunc(items, configResourceTypeStripped)
	return canonicalResourceItemsIn(scan, items), nil
}

// configResourceTypeStripped reports whether item's resource type belongs to a feature this process strips.
func configResourceTypeStripped(item tui.ResourceItem) bool {
	switch item.ResourceType {
	case tui.ResourceSkills:
		return pigstrip.Has(pigstrip.ListFeatures, pigstrip.Skills)
	case tui.ResourcePrompts:
		return pigstrip.Has(pigstrip.ListFeatures, pigstrip.PromptTemplates)
	case tui.ResourceThemes:
		return pigstrip.Has(pigstrip.ListFeatures, pigstrip.Themes)
	}
	return false
}

func configItemKey(item tui.ResourceItem) string {
	return string(item.ResourceType) + "\x00" + codingagent.ResourcePathKey(item.Path)
}
