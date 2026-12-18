package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	fullPlugin      = "plugins/zanadir"
	directoryPlugin = "directory/zanadir"
	skill           = "skills/improve-ci/SKILL.md"
)

var (
	frontmatterField = regexp.MustCompile(`(?m)^(name|description|allowed-tools): (.*)$`)
	// The directory warned of a download-and-execute pattern in an icon whose
	// compressed pixels happened to hold the bytes "|Sh".
	pipedToShell = regexp.MustCompile(`(?i)\|\s*(?:ba|z)?sh`)
)

func readSkill(t *testing.T, plugin string) (map[string]string, string) {
	data, err := os.ReadFile(filepath.Join(plugin, skill))
	require.NoError(t, err)
	parts := strings.SplitN(strings.ReplaceAll(string(data), "\r\n", "\n"), "---\n", 3)
	require.Len(t, parts, 3, plugin)
	fields := map[string]string{}
	for _, m := range frontmatterField.FindAllStringSubmatch(parts[1], -1) {
		fields[m[1]] = m[2]
	}
	return fields, parts[2]
}

// The directory edition triggers like the full skill but runs nothing: it
// reviews CI by reading files, with the catalogue and grading rules it ships.
func TestDirectorySkillReadsInsteadOfRunning(t *testing.T) {
	full, _ := readSkill(t, fullPlugin)
	slim, slimBody := readSkill(t, directoryPlugin)
	assert.Equal(t, full["name"], slim["name"])
	assert.Equal(t, full["description"], slim["description"])

	for _, file := range []string{"reference/README.md", "grading.md"} {
		assert.Contains(t, slimBody, "`"+strings.TrimSuffix(file, "README.md"), file)
		assert.FileExists(t, filepath.Join(directoryPlugin, "skills/improve-ci", file))
	}
	assert.Contains(t, slimBody, "This skill runs no commands.")
	assert.Contains(t, slimBody, "Do not run it for them.")

	var manifests [2]struct{ Name string }
	for i, plugin := range []string{fullPlugin, directoryPlugin} {
		data, err := os.ReadFile(filepath.Join(plugin, ".claude-plugin/plugin.json"))
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(data, &manifests[i]))
	}
	assert.Equal(t, manifests[0].Name, manifests[1].Name)
}

// The directory takes from an unverified organisation only Markdown, text,
// JSON, YAML and images, no file starting with #!, and allowed-tools of
// Read, Grep, Glob and LS.
func TestDirectoryEditionMeetsTheCommunityRules(t *testing.T) {
	slim, _ := readSkill(t, directoryPlugin)
	for _, tool := range strings.Split(slim["allowed-tools"], ",") {
		assert.Contains(t, []string{"Read", "Grep", "Glob", "LS"}, strings.TrimSpace(tool))
	}

	allowed := map[string]bool{".md": true, ".txt": true, ".json": true, ".yaml": true, ".yml": true, ".png": true}
	require.NoError(t, filepath.WalkDir(directoryPlugin, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name := d.Name()
		assert.True(t, allowed[filepath.Ext(name)] || name == "LICENSE", path)
		assert.NotContains(t, []string{".mcp.json", "hooks.json", ".lsp.json", "monitors.json"}, name, path)
		data, err := os.ReadFile(path)
		if err == nil {
			assert.False(t, strings.HasPrefix(string(data), "#!"), path)
			assert.Falsef(t, pipedToShell.Match(data), "%s holds text that reads as piping into a shell", path)
		}
		return err
	}))
}
