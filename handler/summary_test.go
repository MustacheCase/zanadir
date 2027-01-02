package handler

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustacheCase/zanadir/config"
	"github.com/MustacheCase/zanadir/matcher"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/rules"
	"github.com/MustacheCase/zanadir/suggester"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func summaryRepo(t *testing.T, run string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".github", "workflows", "ci.yml"),
		[]byte("on: pull_request\njobs:\n  scan:\n    runs-on: ubuntu-latest\n    steps:\n      - run: "+run+"\n"), 0o600))
	return dir
}

func readSummary(t *testing.T, path string) string {
	t.Helper()
	summary, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(summary)
}

func TestExecuteAddsTheReportToTheJobSummary(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "step_summary")
	require.NoError(t, os.WriteFile(path, []byte("an earlier step\n"), 0o600))

	var out bytes.Buffer
	require.NoError(t, h.Execute(&config.Config{Dir: summaryRepo(t, "trivy fs --exit-code 1 ."), Output: config.OutputJSON, Out: &out, StepSummary: path}))

	assert.Equal(t, byte('{'), out.Bytes()[0], "the report itself keeps its format")
	summary := readSummary(t, path)
	assert.Regexp(t, `^an earlier step\n`, summary, "the summary is appended to")
	assert.Contains(t, summary, "### zanadir")
	assert.Regexp(t, `Star zanadir on GitHub.*\n$`, summary)
}

func TestExecuteAddsTheComparisonToTheJobSummary(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "step_summary")

	var out bytes.Buffer
	err = h.Execute(&config.Config{Dir: summaryRepo(t, "echo hi"), CompareDir: summaryRepo(t, "trivy fs --exit-code 1 ."),
		Output: config.OutputJSON, Out: &out, StepSummary: path})

	var enforceErr *models.EnforceError
	assert.ErrorAs(t, err, &enforceErr, "the removed scanner is a regression")
	summary := readSummary(t, path)
	assert.Contains(t, summary, "SCA")
	assert.Contains(t, summary, "Star zanadir on GitHub")
}

func TestExecuteLeavesASummaryTheReportIsWrittenTo(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "step_summary")

	require.NoError(t, h.Execute(&config.Config{Dir: summaryRepo(t, "echo hi"), Output: config.OutputMarkdown, OutputFile: path, StepSummary: path}))

	summary := readSummary(t, path)
	assert.Contains(t, summary, "### zanadir")
	assert.NotContains(t, summary, "Star zanadir", "the report is not written twice")
}

func summaryHandler(responses ...error) *Handler {
	mockRules := new(MockRuleService)
	mockRules.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})
	mockScan := new(MockScanner)
	mockScan.On("Scan", mock.Anything).Return([]*models.Artifact{}, nil)
	mockMatch := new(MockMatcher)
	mockMatch.On("Match", mock.Anything, mock.Anything).Return([]*matcher.Finding{})
	mockSuggest := new(MockSuggester)
	mockSuggest.On("FindSuggestions", mock.Anything).Return([]*suggester.CategorySuggestion{})
	mockOut := new(MockOutput)
	for _, response := range responses {
		mockOut.On("Response", mock.Anything).Return(response).Once()
	}
	return &Handler{RulesService: mockRules, ScanService: mockScan, MatchService: mockMatch,
		SuggestionService: mockSuggest, OutputService: mockOut}
}

func TestASummaryThatCannotBeWrittenOnlyWarns(t *testing.T) {
	var warnings bytes.Buffer
	stderr = &warnings
	t.Cleanup(func() { stderr = os.Stderr })

	unopenable := t.TempDir()
	assert.NoError(t, summaryHandler(nil).Execute(&config.Config{Dir: t.TempDir(), Output: config.OutputJSON, StepSummary: unopenable}))
	assert.Contains(t, warnings.String(), "Warning: could not write the job summary")

	warnings.Reset()
	path := filepath.Join(t.TempDir(), "step_summary")
	assert.NoError(t, summaryHandler(nil, errors.New("render failed")).Execute(&config.Config{Dir: t.TempDir(), Output: config.OutputJSON, StepSummary: path}))
	assert.Contains(t, warnings.String(), "render failed")
	assert.NotContains(t, readSummary(t, path), "Star zanadir")
}
