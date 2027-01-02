package output

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sampleComparison() Comparison {
	return Comparison{Base: "main", Regressions: []Regression{
		{Category: "SCA", Was: "enforcing", Now: "advisory", Location: ".github/workflows/ci.yml", Repair: "add `--exit-code 1` to the Trivy command"},
		{Category: "Linter", Was: "enforcing", Now: "partial", Reason: "its check is not required to merge", Repair: "require the `lint` check"},
		{Category: "Secrets Detection", Was: "enforcing", Now: NotCovered, Removed: []string{"Gitleaks", "TruffleHog", "ggshield"}},
		{Category: "SAST", Was: "partial", Now: NotCovered},
	}}
}

func TestComparisonAsText(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, render(&buf, Report{Format: config.OutputTable, Compare: &Comparison{Base: "main"}}))
	assert.Equal(t, "No CI regressions against main.\n", buf.String())

	buf.Reset()
	require.NoError(t, render(&buf, Report{Format: config.OutputTable, Compare: &Comparison{Base: "main", Regressions: sampleComparison().Regressions[3:]}}))
	assert.Equal(t, "1 CI regression against main:\n  SAST was partial, now not covered.\n", buf.String())

	buf.Reset()
	c := sampleComparison()
	require.NoError(t, render(&buf, Report{Format: config.OutputTable, Compare: &c}))
	assert.Equal(t, "4 CI regressions against main:\n"+
		"  SCA was enforcing, now advisory (.github/workflows/ci.yml): add `--exit-code 1` to the Trivy command.\n"+
		"  Linter was enforcing, now partial: its check is not required to merge; require the `lint` check.\n"+
		"  Secrets Detection was enforcing, now not covered: Gitleaks, TruffleHog and ggshield removed.\n"+
		"  SAST was partial, now not covered.\n", buf.String())

	boom := errors.New("disk full")
	for ok := 0; ok < 2; ok++ {
		assert.ErrorIs(t, comparisonText(&failAfterWriter{ok: ok, err: boom}, c), boom)
	}
	assert.ErrorIs(t, comparisonText(failingWriter{err: boom}, Comparison{Base: "main"}), boom)
}

func TestComparisonAsMarkdown(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, render(&buf, Report{Format: config.OutputMarkdown, Compare: &Comparison{Base: "main"}}))
	assert.Equal(t, CompareMarker+"\n### zanadir\n\nNo CI regressions against `main`.\n"+MarkdownFooter, buf.String())

	buf.Reset()
	c := sampleComparison()
	require.NoError(t, render(&buf, Report{Format: config.OutputMarkdown, Compare: &c}))
	assert.Contains(t, buf.String(), "This change weakens CI against `main`:\n\n"+
		"- `SCA` was enforcing, now **advisory** in `.github/workflows/ci.yml`: add `--exit-code 1` to the Trivy command\n")
	assert.Contains(t, buf.String(), "- `Secrets Detection` was enforcing, now **not covered**: Gitleaks, TruffleHog and ggshield removed\n")
	assert.Contains(t, buf.String(), "- `SAST` was partial, now **not covered**\n")
	assert.True(t, strings.HasSuffix(buf.String(), MarkdownFooter), "the comment ends with the link back to zanadir")
}

func TestComparisonAsJSON(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, render(&buf, Report{Format: config.OutputJSON, Compare: &Comparison{Base: "main"}}))
	assert.JSONEq(t, `{"base": "main", "regressions": []}`, buf.String())

	buf.Reset()
	c := Comparison{Base: "main", Regressions: sampleComparison().Regressions[2:3]}
	require.NoError(t, render(&buf, Report{Format: config.OutputJSON, Compare: &c}))
	assert.JSONEq(t, `{"base": "main", "regressions": [
		{"category": "Secrets Detection", "was": "enforcing", "now": "not covered", "removed": ["Gitleaks", "TruffleHog", "ggshield"]}
	]}`, buf.String())
}

// A tool's own regression names it under its category.
func TestComparisonOfATool(t *testing.T) {
	c := Comparison{Base: "main", Regressions: []Regression{
		{Category: "Linter", Tool: "golangci-lint", Was: "enforcing", Now: "advisory", Location: "ci.yml"},
		{Category: "SCA", Tool: "Trivy", Was: "enforcing", Now: ToolRemoved},
	}}
	var buf bytes.Buffer
	require.NoError(t, render(&buf, Report{Format: config.OutputTable, Compare: &c}))
	assert.Equal(t, "2 CI regressions against main:\n"+
		"  Linter: golangci-lint was enforcing, now advisory (ci.yml).\n"+
		"  SCA: Trivy was enforcing, now removed.\n", buf.String())

	buf.Reset()
	require.NoError(t, render(&buf, Report{Format: config.OutputMarkdown, Compare: &c}))
	assert.Contains(t, buf.String(), "- `Linter`: `golangci-lint` was enforcing, now **advisory** in `ci.yml`\n")

	buf.Reset()
	require.NoError(t, render(&buf, Report{Format: config.OutputJSON, Compare: &c}))
	assert.JSONEq(t, `{"base": "main", "regressions": [
		{"category": "Linter", "tool": "golangci-lint", "was": "enforcing", "now": "advisory", "location": "ci.yml"},
		{"category": "SCA", "tool": "Trivy", "was": "enforcing", "now": "removed"}
	]}`, buf.String())
}

// A step that got worse is named, and a long list of them is cut short.
func TestComparisonOfSteps(t *testing.T) {
	c := Comparison{Base: "main", Regressions: []Regression{
		{Category: "Linter", Tool: "Ruff", Was: "enforcing", Now: "advisory", Steps: []string{"ruff check"}, Repair: "fix it"},
		{Category: "Unit Tests", Tool: "pytest", Was: "enforcing", Now: "partial", Steps: []string{"a", "b", "c", "d", "e"}},
	}}
	var buf bytes.Buffer
	require.NoError(t, render(&buf, Report{Format: config.OutputTable, Compare: &c}))
	assert.Equal(t, "2 CI regressions against main:\n"+
		"  Linter: Ruff in \"ruff check\" was enforcing, now advisory: fix it.\n"+
		"  Unit Tests: pytest in \"a\", \"b\", \"c\" and 2 more was enforcing, now partial.\n", buf.String())

	buf.Reset()
	require.NoError(t, render(&buf, Report{Format: config.OutputMarkdown, Compare: &c}))
	assert.Contains(t, buf.String(), "- `Linter`: `Ruff` in `ruff check` was enforcing, now **advisory**: fix it\n")

	buf.Reset()
	require.NoError(t, render(&buf, Report{Format: config.OutputJSON, Compare: &c}))
	assert.Contains(t, buf.String(), `"steps": [`)
}

func TestJoinNames(t *testing.T) {
	assert.Equal(t, "", joinNames(nil))
	assert.Equal(t, "a", joinNames([]string{"a"}))
	assert.Equal(t, "a and b", joinNames([]string{"a", "b"}))
}
