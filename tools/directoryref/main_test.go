package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/rules"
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
			assert.NotRegexp(t, "[\"'`]", m[1], name)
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
		{`(?:^|[\s/"'(])sonar(?:qube)?\b`, `"sonarqube" scan`},
		{"run `make`", "run `make`"},
	} {
		safe := grepSafe(tc.in)
		assert.NotContains(t, safe, "?P<", tc.in)
		assert.NotRegexp(t, `(?i)\|\s*(?:ba|z)?sh`, safe, tc.in)
		assert.NotRegexp(t, "[\"'`]", safe, tc.in)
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

func TestRenderRuleDescribesEveryShape(t *testing.T) {
	var b strings.Builder
	renderRule(&b, rules.FileRule{
		ID: "x-rule", ApplyOn: []string{"Job.Package", "Job.Run "}, Ecosystems: []string{"Go"},
		Regex: "x", Unless: "y", UnlessPackage: "z", NoPullRequests: true,
		Weakened: []rules.FileWeakenedWhen{
			{Input: "fail", Equals: "false", Verdict: "advisory"},
			{Input: "level", RunMatches: "none", Verdict: "partial"},
			{RunMatches: "--soft", Verdict: "advisory"},
			{Verdict: "unknown"},
		},
		ExitsZeroUnless: &rules.FileExitsZeroUnless{Input: "args", RunMatches: "--strict", FailWith: "--strict", UnknownWhen: "--config", ConfigFiles: []string{".x.yml"}, HookRewrites: true},
	}, []string{"x"})
	renderRule(&b, rules.FileRule{ID: "never-rule", Name: "Never", ApplyOn: []string{"Artifact.Name"}, Regex: "n", ExitsZeroUnless: &rules.FileExitsZeroUnless{Never: true}}, nil)
	renderRule(&b, rules.FileRule{ID: "cmd-rule", ApplyOn: []string{"Job.Run"}, Regex: "c", ExitsZeroUnless: &rules.FileExitsZeroUnless{RunMatches: "--fail"}}, nil)
	out := b.String()
	for _, want := range []string{
		"### x-rule", "an action or image a step uses, or a run command", "Grep for: `x`", "Covers only these ecosystems: Go",
		"Not counted when", "Not counted from a workflow name", "Advisory when its `fail` input is `false`.",
		"Partial when its `level` input matches", "Advisory when the command matches", "Always unknown.",
		"Fails the build only when its `args` input matches", "add `--strict`", "Unknown, rather than advisory, when the command matches",
		"has `.x.yml`", "pre-commit hook", "Doesn't support pull request runs.",
		"### Never", "Never fails a build on its findings", "Exits 0 on findings unless the command matches",
	} {
		assert.Contains(t, out, want)
	}
}

func TestRenderReportsAnUnreadableRuleFile(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "rules/storage"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "rules/storage/bad.yaml"), []byte("rules: [\n"), 0o644))
	_, err := render(root)
	assert.ErrorContains(t, err, "bad.yaml")
}

func TestWriteReportsAnUnwritableDirectory(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "directory"), nil, 0o644))
	assert.Error(t, write(root, map[string]string{"sca.md": "x"}))
}

func TestMainExitsWithRunsCode(t *testing.T) {
	old := exit
	t.Cleanup(func() { exit = old })
	code := -1
	exit = func(c int) { code = c }
	t.Chdir(t.TempDir())
	main()
	assert.Equal(t, 1, code, "no catalogue in the working directory")
}
