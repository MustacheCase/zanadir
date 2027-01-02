package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"github.com/MustacheCase/zanadir/baseline"
	"github.com/MustacheCase/zanadir/config"
	"github.com/MustacheCase/zanadir/fixer"
	"github.com/MustacheCase/zanadir/gate"
	"github.com/MustacheCase/zanadir/grading"
	"github.com/MustacheCase/zanadir/internal/testrepo"
	"github.com/MustacheCase/zanadir/matcher"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/output"
	"github.com/MustacheCase/zanadir/parser"
	"github.com/MustacheCase/zanadir/remote"
	"github.com/MustacheCase/zanadir/rules"
	"github.com/MustacheCase/zanadir/score"
	"github.com/MustacheCase/zanadir/suggester"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type MockRuleService struct{ mock.Mock }

type MockScanner struct{ mock.Mock }

type MockMatcher struct{ mock.Mock }

type MockSuggester struct{ mock.Mock }

type MockOutput struct{ mock.Mock }

func (m *MockRuleService) GetCategoryRules(category models.CategoryTitle) []*rules.Rule {
	args := m.Called(category)
	return args.Get(0).([]*rules.Rule)
}

func (m *MockScanner) Scan(dir string) ([]*models.Artifact, error) {
	args := m.Called(dir)
	return args.Get(0).([]*models.Artifact), args.Error(1)
}

func (m *MockMatcher) Match(artifacts []*models.Artifact, ruleSet []*rules.Rule) []*matcher.Finding {
	args := m.Called(artifacts, ruleSet)
	return args.Get(0).([]*matcher.Finding)
}

func (m *MockSuggester) FindSuggestions(findings []*matcher.Finding, excludedCategories []string, languages []string, platforms []string) []*suggester.CategorySuggestion {
	args := m.Called(findings)
	return args.Get(0).([]*suggester.CategorySuggestion)
}

func (m *MockOutput) Response(report output.Report) error {
	args := m.Called(report)
	return args.Error(0)
}

var (
	mockRuleService  *MockRuleService
	mockScanner      *MockScanner
	mockMatcher      *MockMatcher
	mockSuggester    *MockSuggester
	mockOutput       *MockOutput
	mockResponseType string
)

func setup() {
	mockRuleService = new(MockRuleService)
	mockScanner = new(MockScanner)
	mockMatcher = new(MockMatcher)
	mockSuggester = new(MockSuggester)
	mockOutput = new(MockOutput)
	mockResponseType = ""

}

// captureDebugLog captures the process's stderr, where the --debug logger
// writes.
func captureDebugLog(f func()) string {
	old := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w

	f()

	w.Close() //nolint:errcheck
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	os.Stderr = old
	return buf.String()
}

func TestHandler_Execute(t *testing.T) {
	setup()

	h := NewHandler(mockRuleService, mockScanner, mockSuggester, mockMatcher, mockOutput)

	config := config.Config{Dir: "test-dir", ExcludedCategories: []string{"dummy"}}
	artifacts := []*models.Artifact{{Name: "artifact1"}}
	findings := []*matcher.Finding{{Category: "Category1"}}
	suggestions := []*suggester.CategorySuggestion{{Name: "Suggestion1"}}

	mockScanner.On("Scan", config.Dir).Return(artifacts, nil)
	mockRuleService.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{}).Times(len(models.CategoryTitles))
	mockMatcher.On("Match", artifacts, []*rules.Rule{}).Return(findings).Times(len(models.CategoryTitles))
	mockSuggester.On("FindSuggestions", mock.Anything).Return(suggestions, nil)
	mockOutput.On("Response", mock.Anything).Return(nil)

	err := h.Execute(&config)

	assert.NoError(t, err)
	mockScanner.AssertExpectations(t)
	mockRuleService.AssertExpectations(t)
	mockMatcher.AssertExpectations(t)
	mockSuggester.AssertExpectations(t)
	mockOutput.AssertExpectations(t)
}

func TestHandler_Execute_ScanError(t *testing.T) {
	setup()

	h := NewHandler(mockRuleService, mockScanner, mockSuggester, mockMatcher, mockOutput)
	config := config.Config{Dir: "test-dir", ExcludedCategories: []string{"dummy"}}
	scanErr := errors.New("scan error")
	mockScanner.On("Scan", config.Dir).Return([]*models.Artifact{}, scanErr)

	err := h.Execute(&config)

	assert.Error(t, err)
	assert.Equal(t, scanErr, err)
	mockScanner.AssertExpectations(t)
}

func TestHandler_Execute_WithSuggestionsAndEnforce(t *testing.T) {
	setup()

	h := NewHandler(mockRuleService, mockScanner, mockSuggester, mockMatcher, mockOutput)

	config := config.Config{Dir: "test-dir", ExcludedCategories: []string{"dummy"}, Enforce: true}
	artifacts := []*models.Artifact{{Name: "artifact1"}}
	findings := []*matcher.Finding{{Category: "Category1"}}
	suggestions := []*suggester.CategorySuggestion{{Name: "Suggestion1"}}

	mockScanner.On("Scan", config.Dir).Return(artifacts, nil)
	mockRuleService.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{}).Times(len(models.CategoryTitles))
	mockMatcher.On("Match", artifacts, []*rules.Rule{}).Return(findings).Times(len(models.CategoryTitles))
	mockSuggester.On("FindSuggestions", mock.Anything, mock.Anything).Return(suggestions)
	mockOutput.On("Response", mock.Anything).Return(nil)

	err := h.Execute(&config)

	assert.Error(t, err)
	assert.IsType(t, &models.EnforceError{}, err)
	mockScanner.AssertExpectations(t)
	mockRuleService.AssertExpectations(t)
	mockMatcher.AssertExpectations(t)
	mockSuggester.AssertExpectations(t)
	mockOutput.AssertExpectations(t)
}

func TestHandler_Execute_DebugMode(t *testing.T) {
	setup()

	cfg := config.Config{
		Dir:                "test-dir",
		ExcludedCategories: []string{},
		Enforce:            false,
		Debug:              true,
	}
	artifacts := []*models.Artifact{{Name: "artifact1"}}
	findings := []*matcher.Finding{{Category: "Category1"}}
	suggestions := []*suggester.CategorySuggestion{{Name: "Suggestion1"}}

	mockScanner.On("Scan", cfg.Dir).Return(artifacts, nil)
	mockRuleService.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{}).Times(len(models.CategoryTitles))
	mockMatcher.On("Match", artifacts, []*rules.Rule{}).Return(findings).Times(len(models.CategoryTitles))
	mockSuggester.On("FindSuggestions", mock.Anything, mock.Anything).Return(suggestions)
	mockOutput.On("Response", mock.Anything).Return(nil)

	out := captureDebugLog(func() {
		err := NewHandler(mockRuleService, mockScanner, mockSuggester, mockMatcher, mockOutput).Execute(&cfg)
		assert.NoError(t, err)
	})

	// Debug output goes to stderr, so it cannot corrupt a report on stdout.
	assert.Contains(t, out, "Starting scan for directory:")
}

// newEnforcementHandler wires mocks reporting the given categories as uncovered.
func newEnforcementHandler(uncovered ...string) *Handler {
	suggestions := make([]*suggester.CategorySuggestion, 0, len(uncovered))
	for _, id := range uncovered {
		suggestions = append(suggestions, &suggester.CategorySuggestion{ID: id, Name: id})
	}

	mockRules := new(MockRuleService)
	mockRules.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})

	mockScanner := new(MockScanner)
	mockScanner.On("Scan", mock.Anything).Return([]*models.Artifact{}, nil)

	mockMatcher := new(MockMatcher)
	mockMatcher.On("Match", mock.Anything, mock.Anything).Return([]*matcher.Finding{})

	mockSuggester := new(MockSuggester)
	mockSuggester.On("FindSuggestions", mock.Anything).Return(suggestions)

	mockOutput := new(MockOutput)
	mockOutput.On("Response", mock.Anything).Return(nil)

	return &Handler{
		RulesService:      mockRules,
		ScanService:       mockScanner,
		MatchService:      mockMatcher,
		SuggestionService: mockSuggester,
		OutputService:     mockOutput,
	}
}

func TestEnforcementDecision(t *testing.T) {
	tests := []struct {
		name      string
		uncovered []string
		cfg       config.Config
		wantFail  bool
		wantIn    string
	}{
		{
			name:      "no enforcement means gaps never fail",
			uncovered: []string{"SCA", "Coverage"},
			cfg:       config.Config{},
			wantFail:  false,
		},
		{
			name:      "enforce fails on any gap",
			uncovered: []string{"Coverage"},
			cfg:       config.Config{Enforce: true},
			wantFail:  true,
			wantIn:    "Coverage",
		},
		{
			name:      "enforce passes when nothing is uncovered",
			uncovered: nil,
			cfg:       config.Config{Enforce: true},
			wantFail:  false,
		},
		{
			// The point of --fail-on: block on security, not performance.
			name:      "fail-on limits enforcement to named categories",
			uncovered: []string{"SCA", "Performance Testing"},
			cfg:       config.Config{FailOn: []string{"SCA"}},
			wantFail:  true,
			wantIn:    "SCA",
		},
		{
			name:      "fail-on ignores categories it does not name",
			uncovered: []string{"Performance Testing"},
			cfg:       config.Config{FailOn: []string{"SCA"}},
			wantFail:  false,
		},
		{
			// config canonicalises FailOn, so the handler sees exact titles.
			name:      "fail-on matches the canonical title",
			uncovered: []string{"SCA"},
			cfg:       config.Config{FailOn: []string{"SCA"}},
			wantFail:  true,
		},
		{
			name:      "fail-on implies enforcement without --enforce",
			uncovered: []string{"SCA"},
			cfg:       config.Config{Enforce: false, FailOn: []string{"SCA"}},
			wantFail:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newEnforcementHandler(tt.uncovered...)
			cfg := tt.cfg
			cfg.Dir = t.TempDir()

			err := h.Execute(&cfg)
			if !tt.wantFail {
				assert.NoError(t, err)
				return
			}
			assert.Error(t, err)
			var enforceErr *models.EnforceError
			assert.True(t, errors.As(err, &enforceErr), "expected an EnforceError")
			if tt.wantIn != "" {
				assert.Contains(t, err.Error(), tt.wantIn)
			}
		})
	}
}

// A baseline lets enforcement be switched on before everything is fixed.
func TestBaselineSuppressesAcceptedGaps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baseline.yaml")
	assert.NoError(t, baseline.Write(path, []string{"SCA", "Coverage"}, nil))

	h := newEnforcementHandler("SCA", "Coverage")
	err := h.Execute(&config.Config{Dir: t.TempDir(), Enforce: true, Baseline: path})
	assert.NoError(t, err, "every gap is in the baseline, so the scan should pass")
}

func TestBaselineStillFailsOnNewGaps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baseline.yaml")
	assert.NoError(t, baseline.Write(path, []string{"SCA"}, nil))

	h := newEnforcementHandler("SCA", "Secrets Detection")
	err := h.Execute(&config.Config{Dir: t.TempDir(), Enforce: true, Baseline: path})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "Secrets Detection")
	assert.NotContains(t, err.Error(), "SCA", "an accepted gap should not be reported as failing")
}

func TestWriteBaselineRecordsCurrentGapsAndPasses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baseline.yaml")

	h := newEnforcementHandler("SCA", "Coverage")
	err := h.Execute(&config.Config{Dir: t.TempDir(), Enforce: true, Baseline: path, WriteBaseline: true})
	assert.NoError(t, err, "writing a baseline should not fail the scan it is derived from")

	b, err := baseline.Load(path)
	assert.NoError(t, err)
	assert.Equal(t, []string{"Coverage", "SCA"}, b.Categories)
}

func TestBaselineLoadErrorIsSurfaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baseline.yaml")
	assert.NoError(t, os.WriteFile(path, []byte("version: 99\n"), 0o600))

	h := newEnforcementHandler("SCA")
	err := h.Execute(&config.Config{Dir: t.TempDir(), Enforce: true, Baseline: path})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported version")
}

func TestWriteBaselineReportsWriteFailure(t *testing.T) {
	h := newEnforcementHandler("SCA")
	cfg := &config.Config{
		WriteBaseline: true,
		Baseline:      filepath.Join(t.TempDir(), "no-such-dir", baseline.DefaultPath),
	}

	err := h.Execute(cfg)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to write baseline")
}

func TestSarifAnchor(t *testing.T) {
	tests := []struct {
		name      string
		dir       string
		artifacts []*models.Artifact
		want      string
	}{
		{
			name:      "repository-relative path",
			dir:       "/repo",
			artifacts: []*models.Artifact{{Location: "/repo/.github/workflows/ci.yml"}},
			want:      ".github/workflows/ci.yml",
		},
		{
			name:      "skips entries without a location",
			dir:       "/repo",
			artifacts: []*models.Artifact{{Location: ""}, {Location: "/repo/.gitlab-ci.yml"}},
			want:      ".gitlab-ci.yml",
		},
		{
			// A path outside the repository would not resolve for a consumer.
			name:      "skips paths outside the scanned directory",
			dir:       "/repo",
			artifacts: []*models.Artifact{{Location: "/elsewhere/ci.yml"}},
			want:      "",
		},
		{
			name:      "no artifacts",
			dir:       "/repo",
			artifacts: nil,
			want:      "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, sarifAnchor(tt.dir, tt.artifacts))
		})
	}
}

func TestHandler_Fix(t *testing.T) {
	h := newEnforcementHandler("Secrets Detection")
	h.SuggestionService = func() suggester.Suggester {
		m := new(MockSuggester)
		m.On("FindSuggestions", mock.Anything, mock.Anything, mock.Anything).Return(
			[]*suggester.CategorySuggestion{{
				ID: "Secrets Detection", Name: "Data Leakage & Secrets Detection",
				Suggestions: []*suggester.Suggestion{
					{Name: "Gitleaks", Repository: "https://github.com/gitleaks/gitleaks"},
				},
			}})
		return m
	}()

	dir := t.TempDir()
	assert.NoError(t, os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755))

	var buf bytes.Buffer
	assert.NoError(t, h.Fix(&config.Config{Dir: dir}, &buf))

	out := buf.String()
	assert.Contains(t, out, "is not covered")
	assert.Contains(t, out, ".github/workflows")
	assert.Contains(t, out, "gitleaks-action")
}

func TestHandler_FixWithNothingUncovered(t *testing.T) {
	h := newEnforcementHandler()

	var buf bytes.Buffer
	assert.NoError(t, h.Fix(&config.Config{Dir: t.TempDir()}, &buf))
	assert.Contains(t, buf.String(), "Nothing to fix")
}

func newFixHandler(categories ...string) *Handler {
	suggestions := make([]*suggester.CategorySuggestion, 0, len(categories))
	for _, id := range categories {
		suggestions = append(suggestions, &suggester.CategorySuggestion{
			ID: id, Name: id,
			Suggestions: []*suggester.Suggestion{
				{Name: "Gitleaks", Repository: "https://github.com/gitleaks/gitleaks"},
			},
		})
	}
	return fixHandlerSuggesting(suggestions...)
}

func fixHandlerSuggesting(suggestions ...*suggester.CategorySuggestion) *Handler {
	h := newEnforcementHandler()
	m := new(MockSuggester)
	m.On("FindSuggestions", mock.Anything, mock.Anything, mock.Anything).Return(suggestions)
	h.SuggestionService = m
	return h
}

func TestHandler_FixWrite(t *testing.T) {
	dir := t.TempDir()
	assert.NoError(t, os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755))

	var buf bytes.Buffer
	assert.NoError(t, newFixHandler("Secrets Detection").Fix(&config.Config{Dir: dir, Write: true}, &buf))

	assert.Contains(t, buf.String(), "Wrote .github/workflows/zanadir-suggested.yml")
	assert.Contains(t, buf.String(), "repeats checkout")

	written, err := os.ReadFile(filepath.Join(dir, ".github", "workflows", "zanadir-suggested.yml"))
	assert.NoError(t, err)
	assert.Contains(t, string(written), "gitleaks-action")
}

func TestHandler_FixWriteWithNothingToWrite(t *testing.T) {
	dir := t.TempDir()
	assert.NoError(t, os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755))

	var buf bytes.Buffer
	assert.NoError(t, newFixHandler().Fix(&config.Config{Dir: dir, Write: true}, &buf))

	assert.Contains(t, buf.String(), "Nothing to write")
	_, err := os.Stat(filepath.Join(dir, ".github", "workflows", "zanadir-suggested.yml"))
	assert.True(t, os.IsNotExist(err), "no file should be written when there is nothing to add")
}

// A category fix has no snippet for is named, both on the screen and in the
// generated file, rather than left out without a word.
func TestHandler_FixWriteNamesTheGaps(t *testing.T) {
	unitTests := &suggester.CategorySuggestion{ID: "Unit Tests", Name: "Unit Tests", Suggestions: []*suggester.Suggestion{{Name: "JUnit"}}}
	secrets := &suggester.CategorySuggestion{ID: "Secrets Detection", Name: "Secrets", Suggestions: []*suggester.Suggestion{{Name: "Gitleaks"}}}
	gap := "Not covered, with no snippet that fits:\n  Unit Tests: no ready-made snippet for this repository; suggested tools: JUnit.\n"

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755))
	var buf bytes.Buffer
	require.NoError(t, fixHandlerSuggesting(secrets, unitTests).Fix(&config.Config{Dir: dir, Write: true}, &buf))
	assert.Contains(t, buf.String(), "Wrote .github/workflows/zanadir-suggested.yml (1 categories).")
	assert.Contains(t, buf.String(), gap)
	written, err := os.ReadFile(filepath.Join(dir, ".github", "workflows", "zanadir-suggested.yml"))
	require.NoError(t, err)
	assert.Contains(t, string(written), "# - Unit Tests: no ready-made snippet")

	buf.Reset()
	require.NoError(t, fixHandlerSuggesting(unitTests).Fix(&config.Config{Dir: t.TempDir(), Write: true}, &buf))
	assert.Equal(t, "Nothing to write: no uncovered category has a snippet that fits.\n"+gap, buf.String())

	boom := errors.New("disk full")
	assert.ErrorIs(t, fixHandlerSuggesting(unitTests).Fix(&config.Config{Dir: t.TempDir(), Write: true}, failingWriter{boom}), boom)
	assert.ErrorIs(t, fixHandlerSuggesting(secrets).Fix(&config.Config{Dir: dir, Write: true}, failingWriter{boom}), boom)
}

type failingWriter struct{ err error }

func (f failingWriter) Write([]byte) (int, error) { return 0, f.err }

func TestHandler_FixWriteRejectsNonGitHubPlatform(t *testing.T) {
	dir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(dir, ".gitlab-ci.yml"), []byte("x"), 0o600))

	var buf bytes.Buffer
	err := newFixHandler("Secrets Detection").Fix(&config.Config{Dir: dir, Write: true}, &buf)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "gitlab")
}

// The generated workflow names the tools it adds. Counting it as coverage made
// each regeneration delete the steps the previous one wrote.
func TestFixIgnoresItsOwnGeneratedWorkflow(t *testing.T) {
	own := &models.Artifact{Name: "zanadir-suggested", Location: "/repo/.github/workflows/zanadir-suggested.yml"}
	theirs := &models.Artifact{Name: "ci", Location: "/repo/.github/workflows/ci.yml"}

	mockRules := new(MockRuleService)
	mockRules.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})

	mockScan := new(MockScanner)
	mockScan.On("Scan", mock.Anything).Return([]*models.Artifact{own, theirs}, nil)

	seen := make([][]*models.Artifact, 0)
	mockMatch := new(MockMatcher)
	mockMatch.On("Match", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		seen = append(seen, args.Get(0).([]*models.Artifact))
	}).Return([]*matcher.Finding{})

	mockSuggest := new(MockSuggester)
	mockSuggest.On("FindSuggestions", mock.Anything).Return([]*suggester.CategorySuggestion{})

	h := &Handler{
		RulesService: mockRules, ScanService: mockScan, MatchService: mockMatch,
		SuggestionService: mockSuggest, OutputService: new(MockOutput),
	}

	var buf bytes.Buffer
	assert.NoError(t, h.Fix(&config.Config{Dir: t.TempDir()}, &buf))

	assert.NotEmpty(t, seen)
	for _, batch := range seen {
		assert.Equal(t, []*models.Artifact{theirs}, batch,
			"the generated workflow must not be matched against")
	}
}

// A Python repository with no manifest was told to run npm ci and npx eslint.
func TestFixFollowsSourceFilesWithoutAManifest(t *testing.T) {
	workflow := "on: [pull_request]\njobs:\n  t:\n    runs-on: ubuntu-latest\n    steps:\n      - run: python -m py_compile src/tool.py\n"
	fix := func(files map[string]string) string {
		files[".git/HEAD"] = "ref: refs/heads/main\n"
		files[".github/workflows/ci.yml"] = workflow
		h, err := Setup()
		require.NoError(t, err)
		var buf bytes.Buffer
		require.NoError(t, h.Fix(&config.Config{Dir: testrepo.Write(t, files)}, &buf))
		return buf.String()
	}

	out := fix(map[string]string{"src/tool.py": "print()\n"})
	assert.NotContains(t, out, "eslint")
	assert.Contains(t, out, "ruff")

	// A JavaScript file found without a manifest has no lockfile for npm ci.
	out = fix(map[string]string{"app.py": "print()\n", "static/app.js": "x()\n"})
	assert.NotContains(t, out, "eslint")
	assert.Contains(t, out, "ruff")

	out = fix(map[string]string{"main.go": "package main\n"})
	assert.NotContains(t, out, "go test -coverprofile")
	assert.Contains(t, out, "no go.mod at the repository root")

	out = fix(map[string]string{"README.md": "scripts\n"})
	assert.NotContains(t, out, "eslint")
	assert.Contains(t, out, "Linting Tools: could not tell the repository's language")
}

func TestExecuteMatchesEveryArtifact(t *testing.T) {
	own := &models.Artifact{Name: "zanadir-suggested", Location: "/repo/.github/workflows/zanadir-suggested.yml"}

	mockRules := new(MockRuleService)
	mockRules.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})
	mockScan := new(MockScanner)
	mockScan.On("Scan", mock.Anything).Return([]*models.Artifact{own}, nil)

	var seen []*models.Artifact
	mockMatch := new(MockMatcher)
	mockMatch.On("Match", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		seen = args.Get(0).([]*models.Artifact)
	}).Return([]*matcher.Finding{})
	mockSuggest := new(MockSuggester)
	mockSuggest.On("FindSuggestions", mock.Anything).Return([]*suggester.CategorySuggestion{})
	mockOut := new(MockOutput)
	mockOut.On("Response", mock.Anything).Return(nil)

	h := &Handler{RulesService: mockRules, ScanService: mockScan, MatchService: mockMatch,
		SuggestionService: mockSuggest, OutputService: mockOut}

	assert.NoError(t, h.Execute(&config.Config{Dir: t.TempDir(), Output: "table"}))
	assert.Equal(t, []*models.Artifact{own}, seen,
		"a committed generated workflow is real coverage for scan")
}

func TestFixPropagatesScanError(t *testing.T) {
	boom := errors.New("not a git repository")
	mockScan := new(MockScanner)
	mockScan.On("Scan", mock.Anything).Return([]*models.Artifact{}, boom)

	h := &Handler{ScanService: mockScan, RulesService: new(MockRuleService)}

	var buf bytes.Buffer
	assert.ErrorIs(t, h.Fix(&config.Config{Dir: t.TempDir()}, &buf), boom)
}

func TestFixWriteSurfacesAWriteFailure(t *testing.T) {
	dir := t.TempDir()
	// .github/workflows occupied by a file, so the directory cannot be created.
	assert.NoError(t, os.MkdirAll(filepath.Join(dir, ".github"), 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(dir, ".github", "workflows"), []byte("x"), 0o600))

	var buf bytes.Buffer
	err := newFixHandler("Secrets Detection").Fix(&config.Config{Dir: dir, Write: true}, &buf)

	assert.Error(t, err)
}

func TestExecutePassesTheScoreToTheReportAndBadge(t *testing.T) {
	setup()

	h := NewHandler(mockRuleService, mockScanner, mockSuggester, mockMatcher, mockOutput)
	badgePath := filepath.Join(t.TempDir(), "badge.json")
	cfg := config.Config{Dir: "test-dir", Badge: badgePath}

	artifacts := []*models.Artifact{{Name: "artifact1"}}
	suggestions := []*suggester.CategorySuggestion{{ID: "SCA", Name: "SCA"}, {ID: "Linter", Name: "Linter"}}

	mockScanner.On("Scan", cfg.Dir).Return(artifacts, nil)
	mockRuleService.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})
	mockMatcher.On("Match", artifacts, []*rules.Rule{}).Return([]*matcher.Finding{})
	mockSuggester.On("FindSuggestions", mock.Anything).Return(suggestions, nil)

	var reported output.Report
	mockOutput.On("Response", mock.Anything).Run(func(args mock.Arguments) {
		reported = args.Get(0).(output.Report)
	}).Return(nil)

	assert.NoError(t, h.Execute(&cfg))

	total := len(models.CategoryTitles)
	assert.Equal(t, score.Score{Covered: total - 2, Total: total}, reported.Score)

	data, err := os.ReadFile(badgePath)
	assert.NoError(t, err)
	assert.Contains(t, string(data), fmt.Sprintf(`"message": "%d/%d"`, total-2, total))
}

func TestExecuteSurfacesABadgeWriteFailure(t *testing.T) {
	setup()

	h := NewHandler(mockRuleService, mockScanner, mockSuggester, mockMatcher, mockOutput)
	cfg := config.Config{Dir: "test-dir", Badge: filepath.Join(t.TempDir(), "no-such-dir", "badge.json")}

	mockScanner.On("Scan", cfg.Dir).Return([]*models.Artifact{}, nil)
	mockRuleService.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})
	mockMatcher.On("Match", mock.Anything, mock.Anything).Return([]*matcher.Finding{})
	mockSuggester.On("FindSuggestions", mock.Anything).Return([]*suggester.CategorySuggestion{}, nil)
	mockOutput.On("Response", mock.Anything).Return(nil)

	err := h.Execute(&cfg)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to write badge")
}

// A baseline records that a gap is accepted, not closed, so it must not move
// the score: a badge that turned green on a committed file would measure
// nothing.
func TestBaselineDoesNotChangeTheScore(t *testing.T) {
	setup()

	h := NewHandler(mockRuleService, mockScanner, mockSuggester, mockMatcher, mockOutput)
	path := filepath.Join(t.TempDir(), "baseline.yaml")
	assert.NoError(t, baseline.Write(path, []string{"SCA"}, nil))

	cfg := config.Config{Dir: "test-dir", Enforce: true, Baseline: path}
	suggestions := []*suggester.CategorySuggestion{{ID: "SCA", Name: "SCA"}}

	mockScanner.On("Scan", cfg.Dir).Return([]*models.Artifact{}, nil)
	mockRuleService.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})
	mockMatcher.On("Match", mock.Anything, mock.Anything).Return([]*matcher.Finding{})
	mockSuggester.On("FindSuggestions", mock.Anything).Return(suggestions, nil)

	var reported output.Report
	mockOutput.On("Response", mock.Anything).Run(func(args mock.Arguments) {
		reported = args.Get(0).(output.Report)
	}).Return(nil)

	assert.NoError(t, h.Execute(&cfg))

	total := len(models.CategoryTitles)
	assert.Equal(t, score.Score{Covered: total - 1, Total: total}, reported.Score)
}

func weakFinding(category, location string, job *models.Job) *matcher.Finding {
	return &matcher.Finding{
		Category: category,
		Location: location,
		Artifact: &models.Artifact{
			Triggers: []models.Trigger{{Event: "pull_request"}},
			Location: location,
		},
		Job: job,
	}
}

func TestWeakenedReportsOnlyWhatItShould(t *testing.T) {
	coe := &models.Job{ContinueOnError: true}
	silent := func(string, ...interface{}) {}

	findings := []*matcher.Finding{
		weakFinding("Secrets Detection", "/repo/.github/workflows/ci.yml", coe),
		// Enforcing, so it must not be reported at all.
		weakFinding("SAST", "/repo/.github/workflows/sast.yml", &models.Job{}),
		// Unreadable, so the category stays quiet rather than being called weak.
		weakFinding("SCA", "/repo/.github/workflows/sca.yml", &models.Job{If: "github.event_name == 'push'"}),
	}

	weaknesses, _ := graded(nil, "/repo", nil, findings, nil, silent)

	assert.Len(t, weaknesses, 1)
	assert.Equal(t, "Secrets Detection", weaknesses[0].Category)
	assert.Equal(t, "advisory", weaknesses[0].Verdict)
	// Reports point at repo-relative paths, not the scan directory's.
	assert.Equal(t, ".github/workflows/ci.yml", weaknesses[0].Location)
}

// Excluding a category says it does not apply; grading it anyway would argue
// with the operator.
func TestWeakenedSkipsExcludedCategories(t *testing.T) {
	coe := &models.Job{ContinueOnError: true}
	weaknesses, _ := graded([]string{"Secrets Detection"}, "/repo", nil, []*matcher.Finding{
		weakFinding("Secrets Detection", "/repo/a.yml", coe),
		weakFinding("Linter", "/repo/b.yml", coe),
	}, nil, func(string, ...interface{}) {})

	assert.Len(t, weaknesses, 1)
	assert.Equal(t, "Linter", weaknesses[0].Category)
}

// Map iteration order is random, so without sorting the report would reshuffle
// between identical runs.
func TestWeakenedIsSorted(t *testing.T) {
	coe := &models.Job{ContinueOnError: true}
	weaknesses, _ := graded(nil, "/repo", nil, []*matcher.Finding{
		weakFinding("Unit Tests", "/repo/c.yml", coe),
		weakFinding("Coverage", "/repo/a.yml", coe),
		weakFinding("Linter", "/repo/b.yml", coe),
	}, nil, func(string, ...interface{}) {})

	names := make([]string, 0, len(weaknesses))
	for _, weakness := range weaknesses {
		names = append(names, weakness.Category)
	}
	assert.Equal(t, []string{"Coverage", "Linter", "Unit Tests"}, names)
}

// A workflow outside the scan directory has no path a report can point at.
func TestWeakenedDropsLocationsOutsideTheScanDirectory(t *testing.T) {
	weaknesses, _ := graded(nil, "/repo", nil, []*matcher.Finding{
		weakFinding("Linter", "/elsewhere/ci.yml", &models.Job{ContinueOnError: true}),
	}, nil, func(string, ...interface{}) {})

	assert.Len(t, weaknesses, 1)
	assert.Empty(t, weaknesses[0].Location)
}

// Covered categories come in the catalogue's order, leave out excluded ones,
// and point at repo-relative paths.
func TestGradedListsCoveredCategoriesAndTheirTools(t *testing.T) {
	tool := func(category, name, location string, job *models.Job) *matcher.Finding {
		f := weakFinding(category, location, job)
		f.Tool = name
		return f
	}
	_, covered := graded([]string{"Linter"}, "/repo", nil, []*matcher.Finding{
		tool("Secrets Detection", "Gitleaks", "/repo/.github/workflows/ci.yml", &models.Job{ContinueOnError: true}),
		tool("SCA", "nancy", "/repo/.github/workflows/ci.yml", &models.Job{}),
		tool("SCA", "nancy", "/elsewhere/ci.yml", &models.Job{}),
		tool("Linter", "Ruff", "/repo/.github/workflows/ci.yml", &models.Job{}),
	}, nil, func(string, ...interface{}) {})

	assert.Equal(t, []output.Coverage{
		{Category: "SCA", Verdict: "enforcing", Tools: []output.Tool{{Name: "nancy", Verdict: "enforcing", Locations: []string{".github/workflows/ci.yml"}}}},
		{Category: "Secrets Detection", Verdict: "advisory", Tools: []output.Tool{{Name: "Gitleaks", Verdict: "advisory", Locations: []string{".github/workflows/ci.yml"}}}},
	}, covered)
}

// The scanner can hand back a nil artifact, and the anchor has to step over it
// rather than dereference it.
func TestSarifAnchorSkipsNilArtifacts(t *testing.T) {
	anchor := sarifAnchor("/repo", []*models.Artifact{
		nil,
		{Location: "/repo/.github/workflows/ci.yml"},
	})
	assert.Equal(t, ".github/workflows/ci.yml", anchor)
}

func TestSarifAnchorWithNothingUsable(t *testing.T) {
	assert.Empty(t, sarifAnchor("/repo", []*models.Artifact{nil, {Location: "/elsewhere/ci.yml"}, {}}))
}

// Code scanning rejects a result without a location, so a repository with no
// CI file zanadir could read still gets one: the README, else the first file.
func TestSarifAnchorFallsBackToAFileThatExists(t *testing.T) {
	dir := testrepo.Write(t, map[string]string{"go.mod": "module x\n", "README.md": "# x\n", ".github/workflows/bad.yml": "on: ["})
	skipped := &models.Artifact{Location: filepath.Join(dir, ".github", "workflows", "bad.yml"), Skipped: "not valid YAML"}
	assert.Equal(t, "README.md", sarifAnchor(dir, []*models.Artifact{skipped}), "a file that was skipped is not an anchor")

	dir = testrepo.Write(t, map[string]string{"go.mod": "module x\n", "main.go": "package main\n"})
	assert.Equal(t, "go.mod", sarifAnchor(dir, nil))
}

// Setup builds the handler the CLI actually runs with, from the embedded rules
// and suggestions. Nothing exercised it, so a bad embed would have surfaced
// only at runtime.
func TestSetup(t *testing.T) {
	h, err := Setup()
	assert.NoError(t, err)
	assert.NotNil(t, h.RulesService)
	assert.NotNil(t, h.ScanService)
	assert.NotNil(t, h.MatchService)
	assert.NotNil(t, h.SuggestionService)
	assert.NotNil(t, h.OutputService)
}

// The workflow fix --write generates is its own output, not the repository's,
// so the second run, which finds it, must write the same file as the first.
func TestFixWriteIsIdempotent(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	dir := testrepo.Write(t, map[string]string{"go.mod": "module x\n", ".git/HEAD": "ref: refs/heads/main\n"})
	workflow := filepath.Join(dir, ".github", "workflows", "zanadir-suggested.yml")

	var written []string
	for range 2 {
		require.NoError(t, h.Fix(&config.Config{Dir: dir, Write: true}, io.Discard))
		data, err := os.ReadFile(workflow)
		require.NoError(t, err)
		written = append(written, string(data))
	}
	assert.Equal(t, written[0], written[1])
	assert.NotContains(t, written[0], "zizmor", "Workflow Security applies once the repository has workflows of its own")
}

// A category both in --fail-on and excluded can never fail, which the
// operator is told; an excluded category is not also called not applicable.
func TestExecuteWarnsOfFailOnExcludedAndLeavesExclusionsOutOfNotApplicable(t *testing.T) {
	warnings := captureStderr(t)
	h, err := Setup()
	require.NoError(t, err)
	dir := testrepo.Write(t, map[string]string{"go.mod": "module x\n", ".git/HEAD": "ref: refs/heads/main\n"})
	report := filepath.Join(t.TempDir(), "report.json")

	err = h.Execute(&config.Config{Dir: dir, Output: config.OutputJSON, OutputFile: report,
		ExcludedCategories: []string{"SAST", "IaC Security"}, FailOn: []string{"SAST"}})
	require.NoError(t, err)

	assert.Contains(t, warnings.String(), "Warning: SAST is both in --fail-on and excluded, so it can never fail the scan")
	data, err := os.ReadFile(report)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "IaC Security")
	assert.Contains(t, string(data), "Workflow Security", "a category that is not applicable, and not excluded, is still named")
}

func TestSetupRejectsABadCustomRule(t *testing.T) {
	_, err := Setup(rules.FileRule{ID: "acme"})
	assert.ErrorContains(t, err, "acme")
}

func TestFixInDebugMode(t *testing.T) {
	setup()
	h := NewHandler(mockRuleService, mockScanner, mockSuggester, mockMatcher, mockOutput)
	cfg := config.Config{Dir: t.TempDir(), Debug: true}

	mockScanner.On("Scan", cfg.Dir).Return([]*models.Artifact{}, nil)
	mockRuleService.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})
	mockMatcher.On("Match", mock.Anything, mock.Anything).Return([]*matcher.Finding{})
	mockSuggester.On("FindSuggestions", mock.Anything).Return([]*suggester.CategorySuggestion{}, nil)

	var buf bytes.Buffer
	assert.NoError(t, h.Fix(&cfg, &buf))
}

func TestExecuteSurfacesAnOutputFailureInDebugMode(t *testing.T) {
	setup()
	h := NewHandler(mockRuleService, mockScanner, mockSuggester, mockMatcher, mockOutput)
	cfg := config.Config{Dir: "test-dir", Debug: true}
	boom := errors.New("disk full")

	mockScanner.On("Scan", cfg.Dir).Return([]*models.Artifact{}, nil)
	mockRuleService.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})
	mockMatcher.On("Match", mock.Anything, mock.Anything).Return([]*matcher.Finding{})
	mockSuggester.On("FindSuggestions", mock.Anything).Return([]*suggester.CategorySuggestion{}, nil)
	mockOutput.On("Response", mock.Anything).Return(boom)

	assert.ErrorIs(t, h.Execute(&cfg), boom)
}

func weakenedCfg(flags func(*config.Config)) *config.Config {
	cfg := &config.Config{Dir: "/repo"}
	flags(cfg)
	return cfg
}

// Turning weak controls into failures overnight would break people, so it
// takes its own flag and --enforce alone does not do it.
func TestEnforcementSeparatesUncoveredFromWeakened(t *testing.T) {
	h := &Handler{}
	silent := func(string, ...interface{}) {}
	uncovered := []string{"SCA"}
	weaknesses := []output.Weakness{{Category: "Secrets Detection", Verdict: "advisory"}}

	tests := []struct {
		name              string
		cfg               *config.Config
		expectedUncovered []string
		expectedWeakened  []string
	}{
		{
			name: "nothing asked for",
			cfg:  weakenedCfg(func(c *config.Config) {}),
		},
		{
			name:              "enforce alone leaves weakened controls alone",
			cfg:               weakenedCfg(func(c *config.Config) { c.Enforce = true }),
			expectedUncovered: []string{"SCA"},
		},
		{
			name:             "fail-on-weakened alone leaves uncovered alone",
			cfg:              weakenedCfg(func(c *config.Config) { c.FailOnWeakened = true }),
			expectedWeakened: []string{"Secrets Detection (advisory)"},
		},
		{
			name:              "both",
			cfg:               weakenedCfg(func(c *config.Config) { c.Enforce = true; c.FailOnWeakened = true }),
			expectedUncovered: []string{"SCA"},
			expectedWeakened:  []string{"Secrets Detection (advisory)"},
		},
		{
			name: "fail-on narrows weakened too",
			cfg: weakenedCfg(func(c *config.Config) {
				c.FailOnWeakened = true
				c.FailOn = []string{"SAST"}
			}),
		},
		{
			name: "fail-on naming the weakened category",
			cfg: weakenedCfg(func(c *config.Config) {
				c.FailOnWeakened = true
				c.FailOn = []string{"Secrets Detection"}
			}),
			expectedWeakened: []string{"Secrets Detection (advisory)"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := h.enforceableCategories(tt.cfg, uncovered, weaknesses, silent)
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedUncovered, result.uncovered)
			assert.Equal(t, tt.expectedWeakened, result.weakened)
		})
	}
}

// Accepting a weakness must not also accept it getting worse later, or the
// baseline would quietly absorb a degradation of the thing it accepted.
func TestBaselineAcceptsAWeaknessButNotItsDegradation(t *testing.T) {
	h := &Handler{}
	silent := func(string, ...interface{}) {}
	path := filepath.Join(t.TempDir(), "base.yaml")
	assert.NoError(t, baseline.Write(path, nil, map[string]string{"Secrets Detection": "partial"}))

	cfg := &config.Config{Dir: "/repo", FailOnWeakened: true, Baseline: path}

	atPartial, err := h.enforceableCategories(cfg, nil,
		[]output.Weakness{{Category: "Secrets Detection", Verdict: "partial"}}, silent)
	assert.NoError(t, err)
	assert.True(t, atPartial.empty(), "the verdict it was accepted at must still pass")

	degraded, err := h.enforceableCategories(cfg, nil,
		[]output.Weakness{{Category: "Secrets Detection", Verdict: "advisory"}}, silent)
	assert.NoError(t, err)
	assert.Equal(t, []string{"Secrets Detection (advisory)"}, degraded.weakened)
}

func TestEnforcementErrorNamesBothKinds(t *testing.T) {
	both := enforcement{uncovered: []string{"SCA"}, weakened: []string{"Linter (advisory)"}}
	assert.Equal(t,
		"uncovered categories: SCA; controls that cannot fail a build: Linter (advisory)",
		both.Error())

	assert.Equal(t, "uncovered categories: SCA", enforcement{uncovered: []string{"SCA"}}.Error())
	assert.Equal(t, "controls that cannot fail a build: Linter (advisory)",
		enforcement{weakened: []string{"Linter (advisory)"}}.Error())
	assert.Empty(t, enforcement{}.Error())
}

// --write-baseline has to record the verdicts, or the baseline it writes could
// not tell a degradation from the state it accepted.
func TestWriteBaselineRecordsWeakenedVerdicts(t *testing.T) {
	setup()
	h := NewHandler(mockRuleService, mockScanner, mockSuggester, mockMatcher, mockOutput)
	path := filepath.Join(t.TempDir(), "base.yaml")
	cfg := config.Config{Dir: "test-dir", Baseline: path, WriteBaseline: true}

	artifact := &models.Artifact{
		Triggers: []models.Trigger{{Event: "pull_request"}},
		Location: "test-dir/ci.yml",
		Jobs:     []*models.Job{{ContinueOnError: true}},
	}
	finding := &matcher.Finding{Category: "Secrets Detection", Location: "test-dir/ci.yml", Artifact: artifact, Job: artifact.Jobs[0]}

	mockScanner.On("Scan", cfg.Dir).Return([]*models.Artifact{artifact}, nil)
	mockRuleService.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})
	mockMatcher.On("Match", mock.Anything, mock.Anything).Return([]*matcher.Finding{finding})
	mockSuggester.On("FindSuggestions", mock.Anything).Return([]*suggester.CategorySuggestion{}, nil)
	mockOutput.On("Response", mock.Anything).Return(nil)

	assert.NoError(t, h.Execute(&cfg))

	loaded, err := baseline.Load(path)
	assert.NoError(t, err)
	verdict, ok := loaded.AcceptedVerdict("Secrets Detection")
	assert.True(t, ok)
	assert.Equal(t, "advisory", verdict)
}

// The report says which CI systems were read, so a repository whose CI was
// found but matched no tool is told apart from one with no CI at all.
func TestExecuteReportsThePlatformsFound(t *testing.T) {
	mockRules := new(MockRuleService)
	mockRules.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})
	mockScan := new(MockScanner)
	mockScan.On("Scan", mock.Anything).Return([]*models.Artifact{}, nil)
	mockMatch := new(MockMatcher)
	mockMatch.On("Match", mock.Anything, mock.Anything).Return([]*matcher.Finding{})
	mockSuggest := new(MockSuggester)
	mockSuggest.On("FindSuggestions", mock.Anything).Return([]*suggester.CategorySuggestion{})
	var reported output.Report
	mockOut := new(MockOutput)
	mockOut.On("Response", mock.Anything).Run(func(args mock.Arguments) {
		reported = args.Get(0).(output.Report)
	}).Return(nil)

	dir := testrepo.Write(t, map[string]string{".gitlab-ci.yml": "test:\n  script: [make]\n", "Jenkinsfile": "sh 'make'\n"})
	h := &Handler{RulesService: mockRules, ScanService: mockScan, MatchService: mockMatch,
		SuggestionService: mockSuggest, OutputService: mockOut}

	assert.NoError(t, h.Execute(&config.Config{Dir: dir, Output: "json"}))
	assert.Equal(t, []string{"gitlab", "jenkins"}, reported.Platforms)
}

func TestExecuteWarnsAboutASkippedFile(t *testing.T) {
	var warnings bytes.Buffer
	stderr = &warnings
	t.Cleanup(func() { stderr = os.Stderr })

	dir := t.TempDir()
	broken := &models.Artifact{Location: filepath.Join(dir, ".github", "workflows", "broken.yml"),
		Skipped: "it is not valid YAML (yaml: line 2: did not find expected key), so the CI platform cannot run it either"}
	mockRules := new(MockRuleService)
	mockRules.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})
	mockScan := new(MockScanner)
	mockScan.On("Scan", mock.Anything).Return([]*models.Artifact{broken, {Location: filepath.Join(dir, "ok.yml")}}, nil)
	mockMatch := new(MockMatcher)
	mockMatch.On("Match", mock.Anything, mock.Anything).Return([]*matcher.Finding{})
	mockSuggest := new(MockSuggester)
	mockSuggest.On("FindSuggestions", mock.Anything).Return([]*suggester.CategorySuggestion{})
	mockOut := new(MockOutput)
	mockOut.On("Response", mock.Anything).Return(nil)

	h := &Handler{RulesService: mockRules, ScanService: mockScan, MatchService: mockMatch,
		SuggestionService: mockSuggest, OutputService: mockOut}
	assert.NoError(t, h.Execute(&config.Config{Dir: dir, Output: "json"}))
	assert.Equal(t, "Warning: skipped .github/workflows/broken.yml: it is not valid YAML "+
		"(yaml: line 2: did not find expected key), so the CI platform cannot run it either\n", warnings.String())
}

func fakeGate(t *testing.T, merge *gate.Gate, err error) *[]remote.Repository {
	t.Helper()
	var asked []remote.Repository
	old := readGate
	readGate = func(repo remote.Repository, _ string) (*gate.Gate, error) {
		asked = append(asked, repo)
		return merge, err
	}
	t.Cleanup(func() { readGate = old })
	return &asked
}

func captureStderr(t *testing.T) *bytes.Buffer {
	t.Helper()
	var warnings bytes.Buffer
	stderr = &warnings
	t.Cleanup(func() { stderr = os.Stderr })
	return &warnings
}

func TestMergeGate(t *testing.T) {
	artifacts := []*models.Artifact{{Jobs: []*models.Job{{Check: "Unit tests"}, {}}}}
	repo := &remote.Repository{Owner: "o", Name: "r"}

	asked := fakeGate(t, nil, nil)
	assert.Nil(t, mergeGate(&config.Config{Repo: repo}, artifacts), "off unless asked for")
	assert.Empty(t, *asked)

	merge := &gate.Gate{Branch: "main", Checks: []gate.Check{{Context: "Unit tests", AppID: 15368}, {Context: "e2e", AppID: 15368}}}
	asked = fakeGate(t, merge, nil)
	assert.Same(t, merge, mergeGate(&config.Config{Repo: repo, RequiredChecks: true}, artifacts))
	assert.Equal(t, []remote.Repository{*repo}, *asked)
	assert.Equal(t, []string{`required check "e2e" is reported by no workflow job, so pull requests wait for it`}, merge.Problems)

	checkout := testrepo.Write(t, map[string]string{".git/config": "[remote \"origin\"]\n\turl = git@github.com:acme/app.git\n"})
	asked = fakeGate(t, &gate.Gate{}, nil)
	assert.NotNil(t, mergeGate(&config.Config{Dir: checkout, RequiredChecks: true}, nil))
	assert.Equal(t, "github.com/acme/app", (*asked)[0].String(), "a checkout is read through its origin")

	warnings := captureStderr(t)
	fakeGate(t, nil, errors.New("rate limited"))
	assert.Nil(t, mergeGate(&config.Config{Repo: repo, RequiredChecks: true}, nil))
	assert.Nil(t, mergeGate(&config.Config{Dir: t.TempDir(), RequiredChecks: true}, nil))
	assert.Contains(t, warnings.String(), "Warning: --required-checks could not read the merge settings (rate limited); grading without them\n")
	assert.Contains(t, warnings.String(), filepath.Join(".git", "config"))
}

func TestReportGate(t *testing.T) {
	assert.Nil(t, reportGate(nil))
	assert.Equal(t, &output.Gate{Branch: "main", Required: []string{"DCO", "lint"}, Scanning: []string{"zizmor"}, Problems: []string{"p"}},
		reportGate(&gate.Gate{Branch: "main", Checks: []gate.Check{{Context: "DCO"}, {Context: "lint"}, {Context: "DCO", AppID: 1}}, Scanning: []string{"zizmor"}, Problems: []string{"p"}}))
}

func TestExecuteGradesAgainstTheMergeSettings(t *testing.T) {
	fakeGate(t, &gate.Gate{Branch: "main"}, nil)
	dir := t.TempDir()
	lint := &models.Artifact{Location: filepath.Join(dir, "ci.yml"), Triggers: []models.Trigger{{Event: "pull_request"}},
		Jobs: []*models.Job{{Check: "lint", Run: "golangci-lint run"}}}

	mockRules := new(MockRuleService)
	mockRules.On("GetCategoryRules", mock.Anything).Return([]*rules.Rule{})
	mockScan := new(MockScanner)
	mockScan.On("Scan", mock.Anything).Return([]*models.Artifact{lint}, nil)
	mockMatch := new(MockMatcher)
	mockMatch.On("Match", mock.Anything, mock.Anything).Return([]*matcher.Finding{
		{Category: "Linter", Location: lint.Location, Artifact: lint, Job: lint.Jobs[0]}})
	mockSuggest := new(MockSuggester)
	mockSuggest.On("FindSuggestions", mock.Anything).Return([]*suggester.CategorySuggestion{})
	var got output.Report
	mockOut := new(MockOutput)
	mockOut.On("Response", mock.Anything).Run(func(args mock.Arguments) { got = args.Get(0).(output.Report) }).Return(nil)

	h := &Handler{RulesService: mockRules, ScanService: mockScan, MatchService: mockMatch,
		SuggestionService: mockSuggest, OutputService: mockOut}
	assert.NoError(t, h.Execute(&config.Config{Dir: dir, Output: "json", RequiredChecks: true, Repo: &remote.Repository{Owner: "o", Name: "r"}}))
	assert.Equal(t, &output.Gate{Branch: "main", Required: []string{}}, got.Gate)
	assert.Contains(t, got.Weakened, output.Weakness{Category: "Linter", Verdict: "partial", Location: "ci.yml", Reason: grading.NotRequired,
		Repair: "require the `lint` check in the default branch's ruleset or branch protection"})
}

type platformsSuggester struct{ got []string }

func (s *platformsSuggester) FindSuggestions(_ []*matcher.Finding, _, _, platforms []string) []*suggester.CategorySuggestion {
	s.got = platforms
	return nil
}

func TestHandler_ExecutePassesDetectedPlatforms(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitlab-ci.yml"), []byte("test:\n  script: [go test ./...]\n"), 0o644))

	h := newEnforcementHandler()
	sug := &platformsSuggester{}
	h.SuggestionService = sug

	require.NoError(t, h.Execute(&config.Config{Dir: dir}))

	assert.Equal(t, []string{parser.GitLab}, sug.got)
	report := h.OutputService.(*MockOutput).Calls[0].Arguments.Get(0).(output.Report)
	assert.Equal(t, []string{parser.GitLab}, report.Platforms)
}

// A scanner that exits 0 on findings only reports, unless a config file the
// repository holds may make it fail.
func TestAnalyseGradesAToolThatOnlyReports(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	silent := func(string, ...interface{}) {}

	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".github", "workflows", "ci.yml"),
		[]byte("on: pull_request\njobs:\n  scan:\n    runs-on: ubuntu-latest\n    steps:\n      - run: trivy fs .\n"), 0o600))

	result, err := h.analyse(&config.Config{Dir: dir}, silent, nil)
	require.NoError(t, err)
	assert.Contains(t, result.weaknesses, output.Weakness{Category: string(models.SCA), Verdict: "advisory", Location: ".github/workflows/ci.yml",
		Repair: "add `--exit-code 1` to the Trivy command"})

	require.NoError(t, os.WriteFile(filepath.Join(dir, "trivy.yaml"), []byte("exit-code: 1\n"), 0o600))
	result, err = h.analyse(&config.Config{Dir: dir}, silent, nil)
	require.NoError(t, err)
	for _, weakness := range result.weaknesses {
		assert.NotEqual(t, string(models.SCA), weakness.Category, "trivy.yaml may set the exit code")
	}

	require.NoError(t, os.WriteFile(filepath.Join(dir, ".github", "workflows", "ci.yml"),
		[]byte("on: pull_request\njobs:\n  scan:\n    runs-on: ubuntu-latest\n    steps:\n      - run: trivy fs --exit-code 0 .\n"), 0o600))
	result, err = h.analyse(&config.Config{Dir: dir}, silent, nil)
	require.NoError(t, err)
	assert.Contains(t, result.weaknesses, output.Weakness{Category: string(models.SCA), Verdict: "advisory", Location: ".github/workflows/ci.yml",
		Repair: "replace `--exit-code 0` with `--exit-code 1` in the Trivy command"}, "the flag outranks trivy.yaml")
}

// lockfile-lint can get its validators from a config file or a package script.
// Config files are presence checks: their contents are never evaluated.
func TestAnalyseLockfileLint(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)

	type testCase struct {
		name, run, packageJSON, configFile, verdict string
	}
	tests := []testCase{
		{name: "no validators", run: "npx lockfile-lint --path package-lock.json", verdict: "advisory"},
		{name: "bare command", run: "npx lockfile-lint", verdict: "unknown"},
		{
			name: "package config is not read", run: "npx lockfile-lint --path package-lock.json", verdict: "advisory",
			packageJSON: `{"lockfile-lint":{"path":"package-lock.json","allowed-hosts":["npm"]}}`,
		},
		{
			name: "validator outranks config", run: "npx lockfile-lint --path package-lock.json --validate-https",
			configFile: ".lockfile-lintrc", verdict: "enforcing",
		},
		{
			name: "nested npm scripts", run: "npm run lint", verdict: "enforcing",
			packageJSON: `{"scripts":{"lint":"npm run lockfile-lint","lockfile-lint":"lockfile-lint --path package-lock.json --validate-https"}}`,
		},
		{
			name: "yarn script", run: "yarn lint:lockfile", verdict: "enforcing",
			packageJSON: `{"scripts":{"lint:lockfile":"lockfile-lint --path yarn.lock --allowed-hosts npm yarn"}}`,
		},
		{
			name: "npm script name is not evidence", run: "npm run lockfile-lint",
			packageJSON: `{"scripts":{"lockfile-lint":"echo checked"}}`,
		},
		{
			name: "yarn script name is not evidence", run: "yarn lint:lockfile-lint",
			packageJSON: `{"scripts":{"lint:lockfile-lint":"echo checked"}}`,
		},
	}
	for _, name := range []string{
		".lockfile-lintrc", ".lockfile-lintrc.json", ".lockfile-lintrc.yaml", ".lockfile-lintrc.yml",
		".lockfile-lintrc.js", ".lockfile-lintrc.cjs", ".lockfile-lintrc.mjs",
		"lockfile-lint.config.js", "lockfile-lint.config.cjs", "lockfile-lint.config.mjs",
	} {
		tests = append(tests, testCase{name: name, run: "npx lockfile-lint --path package-lock.json", configFile: name, verdict: "unknown"})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{
				".git/HEAD":                "ref: refs/heads/main\n",
				".github/workflows/ci.yml": "on: pull_request\njobs:\n  scan:\n    runs-on: ubuntu-latest\n    steps:\n      - run: " + tt.run + "\n",
			}
			if tt.packageJSON != "" {
				files["package.json"] = tt.packageJSON
			}
			if tt.configFile != "" {
				files[tt.configFile] = "{}\n"
			}
			result, err := h.analyse(&config.Config{Dir: testrepo.Write(t, files)}, func(string, ...interface{}) {}, nil)
			require.NoError(t, err)

			var supplyChain *output.Coverage
			for i := range result.covered {
				covered := &result.covered[i]
				assert.NotEqual(t, string(models.SCA), covered.Category)
				if covered.Category == string(models.SupplyChain) {
					supplyChain = covered
				}
			}
			if tt.verdict == "" {
				assert.Nil(t, supplyChain)
				return
			}
			require.NotNil(t, supplyChain)
			assert.Equal(t, output.Coverage{
				Category: string(models.SupplyChain), Verdict: tt.verdict,
				Tools: []output.Tool{{Name: "lockfile-lint", Verdict: tt.verdict, Locations: []string{".github/workflows/ci.yml"}}},
			}, *supplyChain)
			for _, suggestion := range result.suggestions {
				assert.NotEqual(t, string(models.SupplyChain), suggestion.Name)
			}
		})
	}
}

// blastradius's pre-commit hook passes without a .br-indicators list, and
// zanadir can't tell whether the list names anything.
func TestAnalyseGradesTheBlastradiusHookByItsList(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	silent := func(string, ...interface{}) {}
	dir := testrepo.Write(t, map[string]string{
		".git/HEAD":                "ref: refs/heads/main\n",
		".pre-commit-config.yaml":  "repos:\n  - repo: https://github.com/jondot/blastradius\n    rev: v0.1.0\n    hooks:\n      - id: blastradius\n",
		".github/workflows/ci.yml": "on: pull_request\njobs:\n  lint:\n    runs-on: ubuntu-latest\n    steps:\n      - run: pre-commit run --all-files\n",
	})

	result, err := h.analyse(&config.Config{Dir: dir}, silent, nil)
	require.NoError(t, err)
	assert.Contains(t, result.weaknesses, output.Weakness{Category: string(models.SCA), Verdict: "advisory", Location: ".github/workflows/ci.yml"})

	require.NoError(t, os.WriteFile(filepath.Join(dir, ".br-indicators"), []byte("npm:evil-dep@1.2.3\n"), 0o600))
	result, err = h.analyse(&config.Config{Dir: dir}, silent, nil)
	require.NoError(t, err)
	for _, weakness := range result.weaknesses {
		assert.NotEqual(t, string(models.SCA), weakness.Category, "the list may name packages")
	}
}

// StyLua's hook runs it without --check, but pre-commit fails a hook that
// changes a file, so the hook can fail the build as "stylua --check" can.
func TestAnalyseGradesAFormatterHookAsAFailingCheck(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	for run, verdict := range map[string]string{
		"pre-commit run --all-files":         "enforcing",
		"pre-commit run --all-files || true": "advisory",
		"stylua .":                           "advisory",
		"PRE_COMMIT=1 stylua .":              "advisory",
	} {
		dir := testrepo.Write(t, map[string]string{
			".git/HEAD":                "ref: refs/heads/main\n",
			".pre-commit-config.yaml":  "repos:\n  - repo: https://github.com/JohnnyMorganz/StyLua\n    rev: v2.1.0\n    hooks:\n      - id: stylua\n",
			".github/workflows/ci.yml": "on: pull_request\njobs:\n  lint:\n    runs-on: ubuntu-latest\n    steps:\n      - run: " + run + "\n",
		})
		result, err := h.analyse(&config.Config{Dir: dir}, func(string, ...interface{}) {}, nil)
		require.NoError(t, err)
		var tools []output.Tool
		for _, covered := range result.covered {
			tools = append(tools, covered.Tools...)
		}
		assert.Contains(t, tools, output.Tool{Name: "StyLua", Verdict: verdict, Locations: []string{".github/workflows/ci.yml"}}, run)
	}
}

// With --required-checks, a scanner that only reports still holds back a
// merge when the ruleset blocks on its code scanning alerts.
func TestAnalyseCountsCodeScanningMergeProtection(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	silent := func(string, ...interface{}) {}
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".github", "workflows", "ci.yml"),
		[]byte("on: pull_request\njobs:\n  scan:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: aquasecurity/trivy-action@v0.36.0\n        with:\n          scan-type: fs\n          format: sarif\n"), 0o600))
	repo := &remote.Repository{Owner: "o", Name: "r"}
	sca := output.Weakness{Category: string(models.SCA), Verdict: "advisory", Location: ".github/workflows/ci.yml", Repair: "set `exit-code: 1` on the step"}

	fakeGate(t, &gate.Gate{Branch: "main"}, nil)
	result, err := h.analyse(&config.Config{Dir: dir, Repo: repo, RequiredChecks: true}, silent, nil)
	require.NoError(t, err)
	assert.Contains(t, result.weaknesses, sca)

	fakeGate(t, &gate.Gate{Branch: "main", Scanning: []string{"Trivy"}}, nil)
	result, err = h.analyse(&config.Config{Dir: dir, Repo: repo, RequiredChecks: true}, silent, nil)
	require.NoError(t, err)
	assert.NotContains(t, result.weaknesses, sca, "Trivy's alerts block the merge")
}

// The lockfile is read from the scan directory, and only dependency scanning
// answers for it.
func TestWeakenedGradesUnauditableDependenciesPartial(t *testing.T) {
	dir := t.TempDir()
	lock := "[[package]]\nname = \"forked\"\nversion = \"0.1.0\"\nsource = { git = \"https://github.com/example/forked?rev=a#a\" }\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "uv.lock"), []byte(lock), 0o600))
	ci := filepath.Join(dir, ".github", "workflows", "ci.yml")

	weaknesses, _ := graded(nil, dir, nil, []*matcher.Finding{
		weakFinding("SCA", ci, &models.Job{}),
		weakFinding("SAST", ci, &models.Job{}),
	}, nil, func(string, ...interface{}) {})

	require.Len(t, weaknesses, 1)
	assert.Equal(t, output.Weakness{
		Category: "SCA",
		Verdict:  "partial",
		Location: ".github/workflows/ci.yml",
		Reason:   "uv.lock installs forked from a git or URL source, which no dependency scanner can look up",
	}, weaknesses[0])
}

func TestWeakenedGradesUnauditableNPMDependenciesPartial(t *testing.T) {
	dir := t.TempDir()
	lock := `{"lockfileVersion": 3, "packages": {"node_modules/forked": {"resolved": "git+ssh://git@github.com/example/forked.git#a"}}}`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "package-lock.json"), []byte(lock), 0o600))
	ci := filepath.Join(dir, ".github", "workflows", "ci.yml")

	weaknesses, _ := graded(nil, dir, nil, []*matcher.Finding{weakFinding("SCA", ci, &models.Job{})}, nil, func(string, ...interface{}) {})

	require.Len(t, weaknesses, 1)
	assert.Equal(t, "package-lock.json installs forked from a git or URL source, which no dependency scanner can look up", weaknesses[0].Reason)
}

// fix prints the repair for a weakened control; --write never edits an
// existing workflow, so it prints the repair after what it wrote.
func TestFixPrintsTheRepairForAWeakenedControl(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".github", "workflows", "ci.yml"),
		[]byte("on: pull_request\njobs:\n  scan:\n    runs-on: ubuntu-latest\n    steps:\n      - run: trivy fs .\n"), 0o600))
	repair := "Covered, but cannot fully fail the build:\n  SCA (advisory, .github/workflows/ci.yml): add `--exit-code 1` to the Trivy command.\n"

	var buf bytes.Buffer
	require.NoError(t, h.Fix(&config.Config{Dir: dir}, &buf))
	assert.Contains(t, buf.String(), repair)

	buf.Reset()
	require.NoError(t, h.Fix(&config.Config{Dir: dir, Write: true}, &buf))
	assert.Contains(t, buf.String(), "repeats checkout and adds a check to pull requests.\n"+repair)

	boom := errors.New("disk full")
	assert.ErrorIs(t, h.Fix(&config.Config{Dir: dir, Write: true}, &writesThenFails{n: 1, err: boom}), boom)
}

func TestFixWithNothingToWriteStillPrintsTheRepairs(t *testing.T) {
	h := fixHandlerSuggesting()
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".github", "workflows", "ci.yml"),
		[]byte("on: push\njobs:\n  scan:\n    runs-on: ubuntu-latest\n    steps:\n      - run: trivy fs --exit-code 1 .\n"), 0o600))
	real, err := Setup()
	require.NoError(t, err)
	h.RulesService, h.ScanService, h.MatchService = real.RulesService, real.ScanService, real.MatchService

	var buf bytes.Buffer
	require.NoError(t, h.Fix(&config.Config{Dir: dir, Write: true}, &buf))
	assert.Equal(t, "Nothing to write: no uncovered category has a snippet that fits.\n"+
		"Covered, but cannot fully fail the build:\n  SCA (partial, .github/workflows/ci.yml): run it on pull requests: add `pull_request` to the workflow's `on:`, or move the step to a workflow that has it.\n", buf.String())
}

// writesThenFails lets n writes through, then fails.
type writesThenFails struct {
	n   int
	err error
}

func (w *writesThenFails) Write(p []byte) (int, error) {
	if w.n == 0 {
		return 0, w.err
	}
	w.n--
	return len(p), nil
}

// Dependabot proposes updates but cannot block a merge, so fix adds a
// scanner that runs on pull requests, as for an uncovered category.
func TestFixAddsAScannerBesideADependencyBot(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module m\n\ngo 1.26\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".github", "dependabot.yml"),
		[]byte("version: 2\nupdates:\n  - package-ecosystem: gomod\n    directory: /\n    schedule:\n      interval: weekly\n"), 0o600))

	result, err := h.analyse(&config.Config{Dir: dir}, func(string, ...interface{}) {}, nil)
	require.NoError(t, err)
	assert.Contains(t, result.weaknesses, output.Weakness{Category: string(models.SCA), Verdict: "advisory", Location: ".github/dependabot.yml",
		Repair: "add a scanner that runs on pull requests: Dependabot proposes updates but cannot block a merge", AddTool: true})

	var buf bytes.Buffer
	require.NoError(t, h.Fix(&config.Config{Dir: dir}, &buf))
	assert.Contains(t, buf.String(), "is covered only by Dependabot, which cannot block a merge. Add to .github/workflows/security.yml:")
	assert.NotContains(t, buf.String(), "Covered, but cannot fully fail the build:\n  SCA")

	fixService, err := fixer.NewFixService()
	require.NoError(t, err)
	assert.Nil(t, botOnlySnippet(fixService, "No Such Category", result, parser.GitHub, dir))
	assert.Nil(t, botOnlySnippet(fixService, string(models.SCA), result, "no-such-platform", dir), "no template fits")
}

// A scanned repository chooses its package names and its required checks.
// Whatever it puts there, no report format carries a control character, a
// line GitHub would read as a workflow command, a live link or mention, or
// megabytes of its text.
func TestReportsDoNotCarryRepositoryControlledMarkup(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".github", "workflows", "ci.yml"),
		[]byte("on: pull_request\njobs:\n  audit:\n    runs-on: ubuntu-latest\n    steps:\n      - run: npm audit --audit-level=high\n"), 0o600))
	names := []string{"esc\x1b]8;;https://e.example\x07link\x1b[2J", "nl\n::error::forged\n::add-mask::secret", "[x](https://e.example) ![i](https://e.example/i.png) @octocat", strings.Repeat("a", 5<<20)}
	packages := map[string]map[string]string{}
	for _, name := range names {
		packages["node_modules/"+name] = map[string]string{"resolved": "github:a/b"}
	}
	lock, err := json.Marshal(map[string]any{"lockfileVersion": 3, "packages": packages})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "package-lock.json"), lock, 0o600))
	fakeGate(t, &gate.Gate{Branch: "main\u009b2J", Checks: []gate.Check{{Context: "audit"}, {Context: "audit\n::error::forged"}},
		Scanning: []string{"x\x1b[2J"}, Problems: []string{"[x](https://e.example) @octocat"}}, nil)
	repo := &remote.Repository{Owner: "o", Name: "r"}

	link := regexp.MustCompile(`[^\\]\]\(https://e\.example`)
	for _, format := range config.OutputFormats {
		var buf bytes.Buffer
		require.NoError(t, h.Execute(&config.Config{Dir: dir, Output: format, Out: &buf, RequiredChecks: true, Repo: repo}), format)
		out := buf.String()
		assert.Contains(t, out, "installs", format)
		assert.Less(t, len(out), 64<<10, format)
		if i := strings.IndexFunc(out, func(r rune) bool { return r != '\n' && !unicode.IsPrint(r) }); i >= 0 {
			t.Errorf("%s: control character at %q", format, out[max(0, i-60):min(len(out), i+20)])
		}
		for _, line := range strings.Split(out, "\n") {
			assert.False(t, strings.HasPrefix(strings.TrimSpace(line), "::"), "%s: %q", format, line[:min(len(line), 120)])
		}
		if format == config.OutputMarkdown {
			assert.False(t, link.MatchString(out), out)
			assert.NotContains(t, out, "@octocat")
		}
	}
}

func TestRegressions(t *testing.T) {
	coverage := func(category, verdict string, tools ...string) output.Coverage {
		c := output.Coverage{Category: category, Verdict: verdict}
		for _, name := range tools {
			c.Tools = append(c.Tools, output.Tool{Name: name})
		}
		return c
	}
	base := &scanResult{covered: []output.Coverage{
		coverage("SCA", "enforcing", "Trivy"),
		coverage("Secrets Detection", "enforcing", "Gitleaks"),
		coverage("Linter", "partial", "ESLint"),
		coverage("SAST", "enforcing", "CodeQL"),
		coverage("Unit Tests", "unknown", "go test"),
		coverage("IaC Security", "enforcing", "Checkov"),
		coverage("Coverage", "advisory", "Codecov"),
	}}
	head := &scanResult{
		covered: []output.Coverage{
			coverage("SCA", "advisory", "Trivy"),
			coverage("Linter", "partial", "ESLint"),
			coverage("SAST", "unknown", "CodeQL"),
			coverage("Unit Tests", "advisory", "go test"),
			coverage("Coverage", "enforcing", "Codecov"),
		},
		weaknesses: []output.Weakness{{Category: "SCA", Verdict: "advisory", Location: "ci.yml", Repair: "add `--exit-code 1` to the Trivy command"}},
		skipped:    []string{"IaC Security"},
	}
	assert.Equal(t, []output.Regression{
		{Category: "SCA", Was: "enforcing", Now: "advisory", Location: "ci.yml", Repair: "add `--exit-code 1` to the Trivy command"},
		{Category: "Secrets Detection", Was: "enforcing", Now: output.NotCovered, Removed: []string{"Gitleaks"}},
	}, regressions(base, head), "unknown either side, the same verdict, a better one and a category head rules out are not regressions")
}

// A pull request that removes a scanner or lets one pass fails; one that
// leaves CI as it was passes without a word about the rest.
func TestExecuteComparesWithTheBase(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	checkout := func(steps string) string {
		dir := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
		require.NoError(t, os.MkdirAll(filepath.Join(dir, ".github", "workflows"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".github", "workflows", "ci.yml"),
			[]byte("on: pull_request\njobs:\n  scan:\n    runs-on: x\n    steps:\n"+steps), 0o600))
		return dir
	}
	base := checkout("      - run: trivy fs --exit-code 1 .\n      - run: gitleaks detect\n")

	var buf bytes.Buffer
	unrelated := checkout("      - run: trivy fs --exit-code 1 .\n      - run: gitleaks detect\n      - run: echo docs\n")
	require.NoError(t, h.Execute(&config.Config{Dir: unrelated, CompareDir: base, Compare: "main", Output: config.OutputTable, Out: &buf}))
	assert.Equal(t, "No CI regressions against main.\n", buf.String())

	buf.Reset()
	weakened := checkout("      - run: trivy fs --exit-code 1 .\n        continue-on-error: true\n")
	err = h.Execute(&config.Config{Dir: weakened, CompareDir: base, Output: config.OutputTable, Out: &buf})
	var enforceErr *models.EnforceError
	require.ErrorAs(t, err, &enforceErr)
	assert.Equal(t, "CI got worse than "+base+" in SCA, Secrets Detection", err.Error())
	assert.Contains(t, buf.String(), "SCA was enforcing, now advisory (.github/workflows/ci.yml): remove `continue-on-error: true` from the step.\n")
	assert.Contains(t, buf.String(), "Secrets Detection was enforcing, now not covered: Gitleaks removed.\n")

	assert.ErrorContains(t, h.Execute(&config.Config{Dir: weakened, CompareDir: filepath.Join(base, "missing"), Out: &buf}), "scanning the base")
	boom := errors.New("disk full")
	assert.ErrorIs(t, h.Execute(&config.Config{Dir: weakened, CompareDir: base, Output: config.OutputTable, Out: failingWriter{boom}}), boom)
}

// Swallowing a script that collects its failures and exits 1 is a regression.
func TestExecuteComparesASwallowedScript(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	checkout := func(run string) string {
		return testrepo.Write(t, map[string]string{
			".git/config":              "",
			"scripts/check.sh":         "set -e\nfailed=()\ngovulncheck ./... || failed+=(root)\nif ((${#failed[@]})); then exit 1; fi\n",
			".github/workflows/ci.yml": "on: pull_request\njobs:\n  security:\n    runs-on: x\n    steps:\n      - run: " + run + "\n",
		})
	}
	var buf bytes.Buffer
	err = h.Execute(&config.Config{Dir: checkout("bash scripts/check.sh || true"), CompareDir: checkout("bash scripts/check.sh"), Output: config.OutputTable, Out: &buf})
	var enforceErr *models.EnforceError
	require.ErrorAs(t, err, &enforceErr)
	assert.Contains(t, buf.String(), "SCA was enforcing, now advisory")
}

// A tool that stops gating is a regression even when another tool, or a cap,
// keeps the category's verdict from falling.
func TestExecuteComparesEachTool(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	const (
		header      = "on: pull_request\njobs:\n  ci:\n    runs-on: x\n    steps:\n"
		lint        = "      - run: golangci-lint run\n"
		lintPasses  = "      - run: golangci-lint run || true\n"
		maybeStatic = "      - if: ${{ inputs.strict }}\n        run: staticcheck ./...\n"
		static      = "      - run: staticcheck ./...\n"
		otherLint   = "      - run: golangci-lint run ./tools/...\n"
		vuln        = "      - run: govulncheck ./...\n"
		vulnPasses  = "      - run: govulncheck ./... || true\n"
		release     = "on:\n  push:\n    tags: ['v*']\njobs:\n  ci:\n    runs-on: x\n    steps:\n" + vuln
	)
	checkout := func(steps string, more map[string]string) string {
		dir := t.TempDir()
		workflows := filepath.Join(dir, ".github", "workflows")
		require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
		require.NoError(t, os.MkdirAll(workflows, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(workflows, "ci.yml"), []byte(header+steps), 0o600))
		for name, content := range more {
			require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
		}
		return dir
	}
	goAndJava := map[string]string{
		"go.mod":                        "module x\n",
		"pom.xml":                       "<project/>\n",
		".github/workflows/release.yml": release,
	}
	for _, tt := range []struct {
		name, base, head string
		more             map[string]string
		want, categories string
	}{
		{name: "unchanged", base: lint + maybeStatic, head: lint + maybeStatic},
		{
			name: "weakened beside an unknown tool", base: lint + maybeStatic, head: lintPasses + maybeStatic,
			want: "Linter: golangci-lint was enforcing, now advisory (.github/workflows/ci.yml).", categories: "Linter",
		},
		{
			name: "removed beside an unknown tool", base: lint + maybeStatic, head: maybeStatic,
			want: "Linter: golangci-lint was enforcing, now removed.", categories: "Linter",
		},
		{
			name: "weakened beside an enforcing tool", base: lint + static, head: lintPasses + static,
			want: "Linter: golangci-lint was enforcing, now advisory (.github/workflows/ci.yml).", categories: "Linter",
		},
		{name: "replaced by an enforcing tool", base: lint + maybeStatic, head: static},
		{name: "from enforcing to unknown", base: static + lint, head: maybeStatic + lint},
		{
			name: "one step weakened while another enforces", base: lint + otherLint, head: lintPasses + otherLint,
			want: "Linter: golangci-lint in \"golangci-lint run\" was enforcing, now advisory (.github/workflows/ci.yml): " +
				"let golangci-lint's exit status fail the step: drop the `|| …` or the `if` that discards it.", categories: "Linter",
		},
		{name: "one of two steps removed", base: lint + otherLint, head: otherLint},
		{name: "advisory step added", base: lint, head: lint + "      - run: golangci-lint run ./new/... || true\n"},
		{
			name: "weakened in a capped category", base: vuln, head: vulnPasses, more: goAndJava,
			want: "SCA: govulncheck was enforcing, now partial (.github/workflows/ci.yml and .github/workflows/release.yml).", categories: "SCA",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			base := checkout(tt.base, tt.more)
			err := h.Execute(&config.Config{Dir: checkout(tt.head, tt.more), CompareDir: base, Compare: "main", Output: config.OutputTable, Out: &buf})
			if tt.want == "" {
				require.NoError(t, err)
				assert.Equal(t, "No CI regressions against main.\n", buf.String())
				return
			}
			assert.Equal(t, "1 CI regression against main:\n  "+tt.want+"\n", buf.String())
			assert.EqualError(t, err, "CI got worse than main in "+tt.categories)
		})
	}
}

// With --required-checks, the base is graded against the same merge settings,
// read from the checkout's origin.
func TestCompareReadsTheMergeSettingsForTheBase(t *testing.T) {
	h, err := Setup()
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("[remote \"origin\"]\n\turl = https://github.com/o/r.git\n"), 0o600))
	asked := fakeGate(t, &gate.Gate{Branch: "main"}, nil)
	base := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(base, ".git"), 0o755))

	var buf bytes.Buffer
	require.NoError(t, h.Execute(&config.Config{Dir: dir, CompareDir: base, RequiredChecks: true, Output: config.OutputJSON, Out: &buf}))
	assert.Equal(t, []remote.Repository{{Owner: "o", Name: "r"}, {Owner: "o", Name: "r"}}, *asked)
}
