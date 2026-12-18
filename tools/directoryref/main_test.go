package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The reference is regenerated at release time, not in every rule's pull
// request, so this checks what render produces rather than the committed copy.
func TestRenderCoversEveryCategoryWithGrepSafeRegexes(t *testing.T) {
	files, err := render("../..")
	require.NoError(t, err)
	require.Contains(t, files, "README.md")
	for _, title := range models.CategoryTitles {
		name := slug(string(title)) + ".md"
		require.Contains(t, files["README.md"], "("+name+")")
		require.Contains(t, files, name)
	}
	fence := regexp.MustCompile("```regex\n  (.*)\n  ```")
	count := 0
	for name, content := range files {
		for _, m := range fence.FindAllStringSubmatch(content, -1) {
			count++
			assert.NotContains(t, m[1], "?P<", name)
			assert.NotRegexp(t, `(?i)\|\s*(?:ba|z)?sh`, m[1], name)
			_, err := regexp.Compile(m[1])
			assert.NoError(t, err, name)
		}
	}
	assert.Greater(t, count, 250)
	assert.Contains(t, files["secrets-detection.md"], "### Gitleaks")
}

func TestRunReportsAMissingCatalogue(t *testing.T) {
	var stderr strings.Builder
	assert.Equal(t, 1, run(t.TempDir(), &stderr))
	assert.Contains(t, stderr.String(), "directoryref:")
}

func TestRunWritesTheReference(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"rules/storage", "suggester"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, dir), 0o755))
		entries, err := os.ReadDir(filepath.Join("../..", dir))
		require.NoError(t, err)
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".yaml") {
				data, err := os.ReadFile(filepath.Join("../..", dir, e.Name()))
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(filepath.Join(root, dir, e.Name()), data, 0o644))
			}
		}
	}
	assert.Equal(t, 0, run(root, io.Discard))
	assert.FileExists(t, filepath.Join(root, outDir, "linter.md"))
}

func TestGrepSafeKeepsWhatARegexMatches(t *testing.T) {
	for _, tc := range []struct{ in, text string }{
		{`(?P<name>trivy)\s+fs|(?P<name>grype)`, "grype dir:."},
		{`curl\s+\S+\s*\|\s*sh\b`, "curl https://x | sh"},
		{`(?:yamllint|shellcheck)`, "shellcheck a.sh"},
	} {
		safe := grepSafe(tc.in)
		assert.NotContains(t, safe, "?P<", tc.in)
		assert.NotRegexp(t, `(?i)\|\s*(?:ba|z)?sh`, safe, tc.in)
		assert.Equal(t, regexp.MustCompile(tc.in).MatchString(tc.text), regexp.MustCompile(safe).MatchString(tc.text), tc.in)
	}
}

func TestWriteReplacesTheReference(t *testing.T) {
	root := t.TempDir()
	stale := filepath.Join(root, outDir, "removed-category.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(stale), 0o755))
	require.NoError(t, os.WriteFile(stale, []byte("old"), 0o644))
	require.NoError(t, write(root, map[string]string{"sca.md": "new"}))
	assert.NoFileExists(t, stale)
	data, err := os.ReadFile(filepath.Join(root, outDir, "sca.md"))
	require.NoError(t, err)
	assert.Equal(t, "new", string(data))
}
