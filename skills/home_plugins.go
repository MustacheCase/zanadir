package skills

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

type installedPluginsFile struct {
	Version int                                `json:"version"`
	Plugins map[string][]installedPluginRecord `json:"plugins"`
}

type installedPluginRecord struct {
	Scope       string `json:"scope"`
	InstallPath string `json:"installPath"`
	Version     string `json:"version"`
}

type claudeSettingsFile struct {
	EnabledPlugins map[string]bool `json:"enabledPlugins"`
}

type claudePluginManifest struct {
	DefaultEnabled *bool `json:"defaultEnabled"`
}

// discoverClaudePlugins finds skills inside enabled, user-scoped Claude Code
// plugins recorded in installed_plugins.json, skipping any skill already seen.
func discoverClaudePlugins(home string, seen map[string]bool) []*Skill {
	claudeDir := filepath.Join(home, ".claude")
	if cfg := os.Getenv("CLAUDE_CONFIG_DIR"); cfg != "" {
		claudeDir = cfg
	}
	pluginsDir := filepath.Join(claudeDir, "plugins")
	if cacheDir := os.Getenv("CLAUDE_CODE_PLUGIN_CACHE_DIR"); cacheDir != "" {
		pluginsDir = cacheDir
	}

	data, err := os.ReadFile(filepath.Join(pluginsDir, "installed_plugins.json"))
	if err != nil {
		return nil
	}
	var installed installedPluginsFile
	if err := json.Unmarshal(data, &installed); err != nil || len(installed.Plugins) == 0 {
		return nil
	}

	enabled := readEnabledPlugins(filepath.Join(claudeDir, "settings.json"))

	keys := make([]string, 0, len(installed.Plugins))
	for k := range installed.Plugins {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	var found []*Skill
	for _, key := range keys {
		for _, rec := range installed.Plugins[key] {
			if rec.InstallPath == "" || !isHomePluginScope(rec.Scope) {
				continue
			}
			if !isPluginEnabled(key, rec.InstallPath, enabled) {
				continue
			}
			skillsDir := filepath.Join(rec.InstallPath, "skills")
			found = append(found, walkHome(skillsDir, "plugin "+key+"/skills", 0, seen)...)
		}
	}
	return found
}

func readEnabledPlugins(settingsPath string) map[string]bool {
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		return nil
	}
	var settings claudeSettingsFile
	if err := json.Unmarshal(data, &settings); err != nil {
		return nil
	}
	return settings.EnabledPlugins
}

func isHomePluginScope(scope string) bool {
	return scope == "" || scope == "user" || scope == "managed"
}

func isPluginEnabled(key, installPath string, enabled map[string]bool) bool {
	if on, ok := enabled[key]; ok {
		return on
	}
	data, err := os.ReadFile(filepath.Join(installPath, ".claude-plugin", "plugin.json"))
	if err != nil {
		return true
	}
	var manifest claudePluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.DefaultEnabled == nil {
		return true
	}
	return *manifest.DefaultEnabled
}
