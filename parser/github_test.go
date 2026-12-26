package parser_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/internal/testrepo"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testWorkflow = `
name: Test Workflow
jobs:
  build:
    steps:
      - name: Cache
        uses: actions/cache@v3
      - name: Setup Node
        uses: actions/setup-node@v18
  deploy:
    steps:
      - name: Deploy to AWS
        uses: aws-actions/configure-aws-credentials@v2
      - name: Deploy
        uses: ./.github/workflows/deploy.yml
`

// workflows creates a repository with these files in .github/workflows.
func workflows(t *testing.T, files map[string]string) string {
	t.Helper()
	inDir := make(map[string]string, len(files))
	for name, content := range files {
		inDir[filepath.Join(".github", "workflows", name)] = content
	}
	return testrepo.Write(t, inDir)
}

func TestGithubExists(t *testing.T) {
	gp := parser.NewGithubParser()
	assert.True(t, gp.Exists(workflows(t, map[string]string{"test-workflow.yml": testWorkflow})))
	assert.False(t, gp.Exists("nonexistent-dir"))
}

func TestGithubParse(t *testing.T) {
	artifacts, err := parser.NewGithubParser().Parse(workflows(t, map[string]string{"test-workflow.yml": testWorkflow}))
	assert.NoError(t, err)
	assert.Len(t, artifacts, 1)
	assert.Equal(t, "Test Workflow", artifacts[0].Name)
	assert.Len(t, artifacts[0].Jobs, 4)
	expectedJobs := map[string]string{
		"actions/cache":                         "v3",
		"actions/setup-node":                    "v18",
		"aws-actions/configure-aws-credentials": "v2",
		"./.github/workflows/deploy.yml":        "",
	}

	for _, job := range artifacts[0].Jobs {
		assert.Equal(t, expectedJobs[job.Package], job.Version, "Job version mismatch")
	}
}

// The parser previously skipped any step without a `uses:` key.
func TestGithubParserCapturesRunSteps(t *testing.T) {
	dir := workflows(t, map[string]string{"ci.yml": `
name: ci
jobs:
  security:
    steps:
      - uses: actions/checkout@v4
      - name: Scan
        run: trivy fs --exit-code 1 .
`})

	artifacts, err := parser.NewGithubParser().Parse(dir)
	assert.NoError(t, err)
	assert.Len(t, artifacts, 1)

	var runs, packages []string
	for _, job := range artifacts[0].Jobs {
		if job.Run != "" {
			runs = append(runs, job.Run)
		}
		if job.Package != "" {
			packages = append(packages, job.Package)
		}
	}
	assert.Equal(t, []string{"actions/checkout"}, packages)
	assert.Len(t, runs, 1)
	assert.Contains(t, runs[0], "trivy fs")
}

// parseOne writes a single workflow and returns the artifact parsed from it.
func parseOne(t *testing.T, workflow string) *models.Artifact {
	t.Helper()
	artifacts, err := parser.NewGithubParser().Parse(workflows(t, map[string]string{"wf.yml": workflow}))
	assert.NoError(t, err)
	assert.Len(t, artifacts, 1)
	return artifacts[0]
}

func TestParseTriggerShapes(t *testing.T) {
	tests := []struct {
		name     string
		on       string
		expected []models.Trigger
	}{
		{
			name:     "a single event",
			on:       "on: push",
			expected: []models.Trigger{{Event: "push"}},
		},
		{
			name:     "a list of events",
			on:       "on: [push, pull_request]",
			expected: []models.Trigger{{Event: "push"}, {Event: "pull_request"}},
		},
		{
			name:     "a map with a branch filter",
			on:       "on:\n  push:\n    branches: [main, release]\n  pull_request:",
			expected: []models.Trigger{{Event: "push", Branches: []string{"main", "release"}}, {Event: "pull_request"}},
		},
		{
			name:     "a branch filter written as a scalar",
			on:       "on:\n  push:\n    branches: main",
			expected: []models.Trigger{{Event: "push", Branches: []string{"main"}}},
		},
		{
			// schedule's value is a list of crons, not a mapping of filters.
			name:     "an event whose value is not a mapping",
			on:       "on:\n  schedule:\n    - cron: '0 0 * * *'",
			expected: []models.Trigger{{Event: "schedule"}},
		},
		{
			name:     "no triggers at all",
			on:       "",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			artifact := parseOne(t, "name: w\n"+tt.on+"\njobs:\n  a:\n    steps:\n      - run: echo hi\n")
			assert.Equal(t, tt.expected, artifact.Triggers)
		})
	}
}

// A workflow that cannot fail the build is the signal the whole feature is
// for, and it can be set at either level.
func TestParseContinueOnError(t *testing.T) {
	stepLevel := parseOne(t, `
name: w
on: push
jobs:
  a:
    steps:
      - run: gitleaks detect
        continue-on-error: true
`)
	assert.True(t, stepLevel.Jobs[0].ContinueOnError)

	jobLevel := parseOne(t, `
name: w
on: push
jobs:
  a:
    continue-on-error: true
    steps:
      - run: gitleaks detect
`)
	assert.True(t, jobLevel.Jobs[0].ContinueOnError)

	neither := parseOne(t, `
name: w
on: push
jobs:
  a:
    steps:
      - run: gitleaks detect
`)
	assert.False(t, neither.Jobs[0].ContinueOnError)
}

// A matrix build lets some cells fail with an expression. Decoding the field
// as a bool aborted the whole scan; 3 of the 54 most-starred repositories
// tried did this. The expression is kept as a condition grading cannot read.
func TestParseContinueOnErrorExpressions(t *testing.T) {
	artifact := parseOne(t, `
name: w
on: pull_request
jobs:
  a:
    continue-on-error: ${{ matrix.experimental }}
    if: github.event_name == 'pull_request'
    steps:
      - run: gitleaks detect
        continue-on-error: ${{ github.ref != 'refs/heads/main' }}
      - run: trivy fs .
        continue-on-error: "true"
      - run: semgrep ci
        continue-on-error: "False"
`)
	gitleaks, trivy, semgrep := artifact.Jobs[0], artifact.Jobs[1], artifact.Jobs[2]

	assert.False(t, gitleaks.ContinueOnError)
	assert.Equal(t, "continue-on-error: ${{ github.ref != 'refs/heads/main' }}", gitleaks.If)
	assert.Equal(t, "github.event_name == 'pull_request' && continue-on-error: ${{ matrix.experimental }}", gitleaks.JobIf)

	assert.True(t, trivy.ContinueOnError, "a quoted true is still true")
	assert.Empty(t, trivy.If)
	assert.False(t, semgrep.ContinueOnError)
	assert.Empty(t, semgrep.If)
}

// A step that continues on error still fails the job when a later step runs
// on its failed outcome and always fails (opencost, apache/dubbo).
func TestParseReraisedFailure(t *testing.T) {
	for _, tc := range []struct {
		name, raise string
		swallowed   bool
	}{
		{"exit 1", "if: steps.scan.outcome == 'failure'\n        run: |\n          # fail the job\n          echo found\n          exit 1 # explicitly", false},
		{"expression with always", "if: ${{ always() && steps.scan.outcome != 'success' }}\n        run: echo found && exit 2", false},
		{"one of several outcomes", "if: steps.lint.outcome == 'failure' || 'failure' == steps.scan.outcome\n        run: exit 1", false},
		{"pwsh exit", "if: success() && steps.scan.outcome == 'failure'\n        shell: pwsh\n        run: exit 1", false},
		{"github-script", "if: ${{ steps.scan.outcome == 'failure' }}\n        uses: actions/github-script@v7.0.1\n        with:\n          script: |\n            core.setFailed(\"found\")", false},
		{"github-script that may not fail", "if: steps.scan.outcome == 'failure'\n        uses: actions/github-script@v7\n        with:\n          script: if (found) core.setFailed(\"found\")", true},
		{"only reports", "if: steps.scan.outcome == 'failure'\n        run: gh issue create --title found", true},
		{"exits zero first", "if: steps.scan.outcome == 'failure'\n        run: |\n          [ -s report ] || exit 0\n          exit 1", true},
		{"ends in a block", "if: steps.scan.outcome == 'failure'\n        run: |\n          if [ -s report ]; then\n            exit 1\n          fi", true},
		{"needs another condition", "if: steps.scan.outcome == 'failure' && github.event_name == 'push'\n        run: exit 1", true},
		{"needs both outcomes", "if: steps.lint.outcome == 'failure' && steps.scan.outcome == 'failure'\n        run: exit 1", true},
		{"after a failure", "if: failure() && steps.scan.outcome == 'failure'\n        run: exit 1", true},
		{"negated", "if: \"!(steps.scan.outcome == 'success')\"\n        run: exit 1", true},
		{"conclusion stays success", "if: steps.scan.conclusion == 'failure'\n        run: exit 1", true},
		{"other step", "if: steps.lint.outcome == 'failure'\n        run: exit 1", true},
		{"itself continues", "if: steps.scan.outcome == 'failure'\n        continue-on-error: true\n        run: exit 1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			artifact := parseOne(t, `
name: w
on: pull_request
jobs:
  a:
    steps:
      - id: scan
        run: trivy fs --exit-code 1 .
        continue-on-error: true
      - `+tc.raise+`
`)
			assert.Equal(t, tc.swallowed, artifact.Jobs[0].ContinueOnError)
		})
	}

	jobLevel := parseOne(t, `
name: w
on: pull_request
jobs:
  a:
    continue-on-error: true
    steps:
      - id: scan
        run: trivy fs --exit-code 1 .
        continue-on-error: true
      - if: steps.scan.outcome == 'failure'
        run: exit 1
`)
	assert.True(t, jobLevel.Jobs[0].ContinueOnError, "the job itself may still fail")
}

// Both conditions gate the step and they are separate expressions, so merging
// them would lose which one is responsible.
func TestParseConditionsStaySeparate(t *testing.T) {
	artifact := parseOne(t, `
name: w
on: push
jobs:
  a:
    if: github.ref == 'refs/heads/main'
    steps:
      - run: gitleaks detect
        if: matrix.os == 'ubuntu-latest'
`)
	assert.Equal(t, "matrix.os == 'ubuntu-latest'", artifact.Jobs[0].If)
	assert.Equal(t, "github.ref == 'refs/heads/main'", artifact.Jobs[0].JobIf)
}

func TestParseNeedsAcceptsScalarOrList(t *testing.T) {
	scalar := parseOne(t, "name: w\non: push\njobs:\n  a:\n    needs: build\n    steps:\n      - run: x\n")
	assert.Equal(t, []string{"build"}, scalar.Jobs[0].Needs)

	list := parseOne(t, "name: w\non: push\njobs:\n  a:\n    needs: [build, test]\n    steps:\n      - run: x\n")
	assert.Equal(t, []string{"build", "test"}, list.Jobs[0].Needs)
}

// Action inputs are written as booleans and numbers as often as strings, and
// every consumer wants to match text.
func TestParseWithFlattensToStrings(t *testing.T) {
	artifact := parseOne(t, `
name: w
on: push
jobs:
  a:
    steps:
      - uses: aquasecurity/tfsec-action@v1.0.0
        with:
          soft_fail: true
          additional_args: --exclude-downloaded-modules
          retries: 3
`)
	assert.Equal(t, map[string]string{
		"soft_fail":       "true",
		"additional_args": "--exclude-downloaded-modules",
		"retries":         "3",
	}, artifact.Jobs[0].With)

	none := parseOne(t, "name: w\non: push\njobs:\n  a:\n    steps:\n      - run: x\n")
	assert.Nil(t, none.Jobs[0].With)
}

func TestHasTrigger(t *testing.T) {
	artifact := parseOne(t, "name: w\non: [push, schedule]\njobs:\n  a:\n    steps:\n      - run: x\n")
	assert.True(t, artifact.HasTrigger("push"))
	assert.True(t, artifact.HasTrigger("schedule"))
	assert.False(t, artifact.HasTrigger("pull_request"))
}

// These workflows come from repositories zanadir did not write. A field it
// cannot read must degrade to empty, never abort the scan: an earlier version
// of this parser returned an error for "needs: [build, {b: c}]", which took
// the whole repository's scan down with one odd workflow.
func TestParseToleratesMalformedFields(t *testing.T) {
	tests := []struct {
		name             string
		workflow         string
		expectedTriggers []models.Trigger
		expectedNeeds    []string
	}{
		{
			name:             "a needs sequence with a non-scalar entry keeps the rest",
			workflow:         "name: w\non: push\njobs:\n  a:\n    needs: [build, {b: c}]\n    steps:\n      - run: z\n",
			expectedTriggers: []models.Trigger{{Event: "push"}},
			expectedNeeds:    []string{"build"},
		},
		{
			name:             "a needs mapping is ignored",
			workflow:         "name: w\non: push\njobs:\n  a:\n    needs:\n      x: y\n    steps:\n      - run: z\n",
			expectedTriggers: []models.Trigger{{Event: "push"}},
			expectedNeeds:    nil,
		},
		{
			name:             "a trigger list with a non-scalar entry keeps the rest",
			workflow:         "name: w\non: [push, {a: b}]\njobs:\n  a:\n    steps:\n      - run: z\n",
			expectedTriggers: []models.Trigger{{Event: "push"}},
			expectedNeeds:    nil,
		},
		{
			name:             "an empty trigger scalar yields none",
			workflow:         "name: w\non: \"\"\njobs:\n  a:\n    steps:\n      - run: z\n",
			expectedTriggers: nil,
			expectedNeeds:    nil,
		},
		{
			name:             "an empty event name is skipped",
			workflow:         "name: w\non:\n  \"\": {}\n  push:\njobs:\n  a:\n    steps:\n      - run: z\n",
			expectedTriggers: []models.Trigger{{Event: "push"}},
			expectedNeeds:    nil,
		},
		{
			name:             "a branch filter that is a mapping is ignored",
			workflow:         "name: w\non:\n  push:\n    branches:\n      x: y\njobs:\n  a:\n    steps:\n      - run: z\n",
			expectedTriggers: []models.Trigger{{Event: "push"}},
			expectedNeeds:    nil,
		},
		{
			name:             "a needs sequence with no readable entry yields none",
			workflow:         "name: w\non: push\njobs:\n  a:\n    needs: [{a: b}]\n    steps:\n      - run: z\n",
			expectedTriggers: []models.Trigger{{Event: "push"}},
			expectedNeeds:    nil,
		},
		{
			name:             "a mapping of only empty event names yields none",
			workflow:         "name: w\non:\n  \"\": {}\njobs:\n  a:\n    steps:\n      - run: z\n",
			expectedTriggers: nil,
			expectedNeeds:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			artifact := parseOne(t, tt.workflow)
			assert.Equal(t, tt.expectedTriggers, artifact.Triggers)
			assert.Len(t, artifact.Jobs, 1)
			assert.Equal(t, tt.expectedNeeds, artifact.Jobs[0].Needs)
		})
	}
}

// A step with neither run nor uses - a bare name, or a step commented down to
// nothing - carries no tool and must not become an empty job record.
func TestParseSkipsStepsWithNoTool(t *testing.T) {
	artifact := parseOne(t, `
name: w
on: push
jobs:
  a:
    steps:
      - name: just a label
      - run: gitleaks detect
`)
	assert.Len(t, artifact.Jobs, 1)
	assert.Equal(t, "gitleaks detect", artifact.Jobs[0].Run)
}

func TestGithubExistsRejectsADirectoryWithNoWorkflow(t *testing.T) {
	assert.False(t, parser.NewGithubParser().Exists(t.TempDir()))
	assert.False(t, parser.NewGithubParser().Exists(workflows(t, map[string]string{"README.md": "x"})))
}

func TestParseSkipsSubdirectories(t *testing.T) {
	dir := workflows(t, map[string]string{
		"wf.yml":            "name: w\non: push\njobs:\n  a:\n    steps:\n      - run: z\n",
		"nested/inside.yml": "name: n\non: push\njobs:\n  a:\n    steps:\n      - run: z\n",
	})

	artifacts, err := parser.NewGithubParser().Parse(dir)
	assert.NoError(t, err)
	assert.Len(t, artifacts, 1)
}

// GitHub refuses to run a workflow that is not valid YAML, so it is skipped
// with the reason and the other workflows are still read.
func TestParseSkipsUnparseableYAML(t *testing.T) {
	artifacts, err := parser.NewGithubParser().Parse(workflows(t, map[string]string{
		"broken.yml":    "name: w\n  jobs: [oops\n",
		"duplicate.yml": "jobs:\n  build:\n    if: false\n    if: true\n",
		"empty.yml":     "",
		"shaped.yml":    "on: pull_request\njobs: [1, 2]\n",
		"lint.yml":      "jobs:\n  lint:\n    steps:\n      - uses: golangci/golangci-lint-action@v6\n",
	}))
	require.NoError(t, err)
	skipped := map[string]string{}
	jobs := 0
	for _, a := range artifacts {
		skipped[filepath.Base(a.Location)] = a.Skipped
		jobs += len(a.Jobs)
	}
	assert.Contains(t, skipped["broken.yml"], "line 2")
	assert.Equal(t, `it is not valid YAML (yaml: unmarshal errors: line 4: mapping key "if" already defined at line 3), so the CI platform cannot run it either`, skipped["duplicate.yml"])
	assert.Empty(t, skipped["empty.yml"], "an empty file is valid, if pointless")
	assert.Contains(t, skipped["shaped.yml"], "it is valid YAML but not shaped as the CI platform expects (yaml: unmarshal errors: line 2: cannot unmarshal")
	assert.Empty(t, skipped["lint.yml"])
	assert.Equal(t, 1, jobs)
}

// Grading against required checks needs the name each job reports under.
func TestGithubParserRecordsCheckNames(t *testing.T) {
	artifact := parseOne(t, `on: pull_request
jobs:
  lint:
    name: Static analysis
    steps:
      - run: golangci-lint run
  unit:
    steps:
      - run: go test ./...
  codeql:
    uses: ./.github/workflows/codeql.yml
    if: github.event_name == 'pull_request'
`)
	checks := map[string]string{}
	for _, job := range artifact.Jobs {
		checks[job.Name] = job.Check
	}
	assert.Equal(t, map[string]string{"lint": "Static analysis", "unit": "unit", "codeql": "codeql"}, checks)
}

func byFile(t *testing.T, files map[string]string) map[string]*models.Artifact {
	t.Helper()
	artifacts, err := parser.NewGithubParser().Parse(workflows(t, files))
	require.NoError(t, err)
	out := map[string]*models.Artifact{}
	for _, a := range artifacts {
		out[filepath.Base(a.Location)] = a
	}
	return out
}

func events(a *models.Artifact) []string {
	var names []string
	for _, trigger := range a.Triggers {
		names = append(names, trigger.Event)
	}
	return names
}

// on: workflow_call says nothing about when a workflow runs; its callers do.
func TestReusableWorkflowsInheritTheirCallers(t *testing.T) {
	got := byFile(t, map[string]string{
		"ci.yml":      "on: pull_request\njobs:\n  security:\n    uses: ./.github/workflows/scan.yml\n  remote:\n    uses: org/sec/.github/workflows/gitleaks.yml@v1\n",
		"scan.yml":    "on:\n  workflow_call:\n  schedule: [{cron: '0 3 * * *'}]\njobs:\n  leaks:\n    name: Leaks\n    runs-on: x\n    steps:\n      - run: gitleaks detect\n  deeper:\n    uses: ./.github/workflows/deep.yml\n",
		"deep.yml":    "on: workflow_call\njobs:\n  sast:\n    runs-on: x\n    steps:\n      - run: semgrep scan\n",
		"release.yml": "on: {push: {tags: ['v*']}}\njobs:\n  a:\n    uses: ./.github/workflows/sign.yml\n  b:\n    if: github.repository == 'o/r'\n    continue-on-error: true\n    uses: ./.github/workflows/sign.yml\n",
		"sign.yml":    "on: workflow_call\njobs:\n  cosign:\n    runs-on: x\n    steps:\n      - run: cosign sign\n",
		"soft.yml":    "on: pull_request\njobs:\n  a:\n    continue-on-error: true\n    uses: ./.github/workflows/lint.yml\n",
		"lint.yml":    "on: workflow_call\njobs:\n  lint:\n    runs-on: x\n    steps:\n      - run: golangci-lint run\n",
		"self.yml":    "on: workflow_call\njobs:\n  again:\n    uses: ./.github/workflows/self.yml\n",
	})

	assert.ElementsMatch(t, []string{"workflow_call", "schedule", "pull_request"}, events(got["scan.yml"]))
	assert.ElementsMatch(t, []string{"workflow_call", "schedule", "pull_request"}, events(got["deep.yml"]), "through a chain of calls")
	assert.Equal(t, []string{"workflow_call"}, events(got["self.yml"]))

	job := func(file, name string) *models.Job {
		for _, j := range got[file].Jobs {
			if j.Name == name {
				return j
			}
		}
		t.Fatalf("%s has no job %s", file, name)
		return nil
	}
	assert.Equal(t, "security / Leaks", job("scan.yml", "leaks").Check, "one caller: checks report as caller / job")
	assert.Equal(t, "security / deeper", job("scan.yml", "deeper").Check)
	assert.Equal(t, "cosign", job("sign.yml", "cosign").Check, "two callers: no single prefix")
	assert.Equal(t, "github.repository == 'o/r'", job("sign.yml", "cosign").JobIf, "a caller's condition carries over")
	assert.False(t, job("sign.yml", "cosign").ContinueOnError, "one caller can still fail the build")
	assert.True(t, job("lint.yml", "lint").ContinueOnError, "every caller may fail")

	remote := job("ci.yml", "remote")
	assert.Equal(t, "org/sec/.github/workflows/gitleaks.yml", remote.Package, "a remote reusable workflow can be matched by its path")
	assert.Equal(t, "v1", remote.Version)
}

// A caller's condition, continue-on-error and inputs reach the end of a chain
// of calls however the map of callers happens to be ordered.
func TestReusableWorkflowChainsSettleInOrder(t *testing.T) {
	files := map[string]string{
		"top.yml":    "on: pull_request\njobs:\n  ci:\n    if: github.repository == 'o/r'\n    continue-on-error: true\n    uses: ./.github/workflows/mid.yml\n    with:\n      target: ./pkg\n",
		"mid.yml":    "on:\n  workflow_call:\n    inputs:\n      target: {type: string}\njobs:\n  tests:\n    uses: ./.github/workflows/bottom.yml\n    with:\n      dir: ${{ inputs.target }}\n",
		"bottom.yml": "on:\n  workflow_call:\n    inputs:\n      dir: {type: string}\njobs:\n  test:\n    runs-on: x\n    steps:\n      - run: go test ${{ inputs.dir }}\n",
	}
	for range 30 {
		bottom := byFile(t, files)["bottom.yml"].Jobs[0]
		assert.Equal(t, "github.repository == 'o/r'", bottom.JobIf)
		assert.True(t, bottom.ContinueOnError)
		assert.Equal(t, "go test ./pkg", bottom.Run)
	}
}

// django runs flake8 through liskin/gh-problem-matcher-wrap's run: input.
func TestGithubParserReadsACommandPassedToAnAction(t *testing.T) {
	artifact := parseOne(t, `on: pull_request
jobs:
  lint:
    runs-on: ubuntu-latest
    steps:
      - uses: liskin/gh-problem-matcher-wrap@v3
        with:
          linters: flake8
          run: flake8
      - uses: nick-fields/retry@v3
        with:
          command: go test ./...
      - uses: actions/github-script@v7
        with:
          script: console.log("not a shell command")
`)
	runs := map[string]string{}
	for _, job := range artifact.Jobs {
		runs[job.Package] = job.Run
	}
	assert.Equal(t, "flake8", runs["liskin/gh-problem-matcher-wrap"])
	assert.Equal(t, "go test ./...", runs["nick-fields/retry"])
	assert.Empty(t, runs["actions/github-script"])
}

func TestGithubParserWrapsJuliaShellSteps(t *testing.T) {
	artifact := parseOne(t, `on: pull_request
jobs:
  julia:
    runs-on: ubuntu-latest
    steps:
      - shell: julia --color=yes {0}
        run: |
          using Pkg
          Pkg.test(coverage=true)
      - shell: bash
        run: echo ok
`)
	require.Len(t, artifact.Jobs, 2)
	assert.Equal(t, "julia -e 'using Pkg\nPkg.test(coverage=true)\n'", artifact.Jobs[0].Run)
	assert.Equal(t, "echo ok", artifact.Jobs[1].Run)
}

func TestGithubParserWrapsRscriptShellSteps(t *testing.T) {
	artifact := parseOne(t, `on: pull_request
jobs:
  rcheck:
    runs-on: ubuntu-latest
    steps:
      - shell: Rscript {0}
        run: lintr::lint_package()
      - shell: Rscript {0}
        run: |
          tests <- testthat::test_local(reporter = 'summary')
      - shell: Rscript.exe {0}
        run: lintr::lint_dir()
      - shell: bash
        run: echo ok
`)
	require.Len(t, artifact.Jobs, 4)
	assert.Equal(t, "Rscript -e 'lintr::lint_package()'", artifact.Jobs[0].Run)
	assert.Equal(t, "Rscript -e 'tests <- testthat::test_local(reporter = '\\''summary'\\'')\n'", artifact.Jobs[1].Run)
	assert.Equal(t, "Rscript -e 'lintr::lint_dir()'", artifact.Jobs[2].Run)
	assert.Equal(t, "echo ok", artifact.Jobs[3].Run)
}

func TestGithubParserReadsGoreleaserActionArgs(t *testing.T) {
	artifact := parseOne(t, "on: {push: {tags: ['v*']}}\njobs:\n  release:\n    runs-on: x\n    steps:\n      - uses: goreleaser/goreleaser-action@v6\n        with:\n          args: release --clean\n      - uses: goreleaser/goreleaser-action@v6\n")
	var runs []string
	for _, job := range artifact.Jobs {
		runs = append(runs, job.Run)
	}
	assert.ElementsMatch(t, []string{"goreleaser release --clean", "goreleaser"}, runs)
}

// r-lib/actions/check-r-package runs R CMD check with its args input, which
// replaces the action's default when it is set, even to nothing.
func TestGithubParserReadsCheckRPackageActionArgs(t *testing.T) {
	artifact := parseOne(t, "on: pull_request\njobs:\n  rcmdcheck:\n    runs-on: x\n    steps:\n"+
		"      - uses: r-lib/actions/check-r-package@v2\n"+
		"      - uses: r-lib/actions/check-r-package@v2\n        with:\n          args: 'c(\"--no-manual\", \"--no-tests\")'\n"+
		"      - uses: r-lib/actions/check-r-package@v2\n        with:\n          args: '\"--no-manual\"'\n"+
		"      - uses: r-lib/actions/check-r-package@v2\n        with:\n          args: ''\n")
	var runs []string
	for _, job := range artifact.Jobs {
		runs = append(runs, job.Run)
	}
	assert.Equal(t, []string{`R CMD check c("--no-manual", "--as-cran")`, `R CMD check c("--no-manual", "--no-tests")`, `R CMD check "--no-manual"`, "R CMD check "}, runs)
}

func TestGithubParserReadsBlackActionAsItsCommand(t *testing.T) {
	artifact := parseOne(t, "on: pull_request\njobs:\n  format:\n    runs-on: x\n    steps:\n"+
		"      - uses: psf/black@stable\n"+
		"      - uses: psf/black@stable\n        with:\n          options: --check --verbose -l88\n          src: ./sgm ./scripts\n"+
		"      - uses: psf/black@stable\n        with:\n          options: --line-length 101\n"+
		"      - uses: psf/black@stable\n        with:\n          options: ''\n"+
		"      - uses: psf/black@stable\n        with:\n          black_args: knowledge_storm --check\n          options: --line-length 101\n")
	var runs []string
	for _, job := range artifact.Jobs {
		runs = append(runs, job.Run)
	}
	assert.Equal(t, []string{"black --check --diff .", "black --check --verbose -l88 ./sgm ./scripts", "black --line-length 101 .",
		"black .", "black knowledge_storm --check"}, runs, "options replaces the default, and black_args replaces options and src")
}

func TestGithubParserReadsCargoDenyActionAsItsCommand(t *testing.T) {
	steps := `
      - uses: EmbarkStudios/cargo-deny-action@v2
      - uses: embarkstudios/cargo-deny-action@v2
        with:
          command: check bans
          arguments: ""
      - uses: EmbarkStudios/cargo-deny-action@v2
        with:
          command: check
          arguments: --workspace
          command-arguments: |
            advisories
            bans
`
	want := []string{"cargo deny --all-features check", "cargo deny check bans", "cargo deny --workspace check advisories bans"}
	runs := func(jobs []*models.Job) []string {
		var runs []string
		for _, job := range jobs {
			if strings.EqualFold(job.Package, "EmbarkStudios/cargo-deny-action") {
				runs = append(runs, job.Run)
			}
		}
		return runs
	}

	artifact := parseOne(t, "on: pull_request\njobs:\n  deny:\n    runs-on: x\n    steps:"+steps)
	assert.Equal(t, want, runs(artifact.Jobs))

	jobs := compositeRepo(t, map[string]string{
		".github/workflows/ci.yml":        "on: pull_request\njobs:\n  deny:\n    steps:\n      - uses: ./.github/actions/deny\n",
		".github/actions/deny/action.yml": "runs:\n  using: composite\n  steps:" + steps,
	})
	assert.Equal(t, want, runs(jobs), "in a local composite action")
}

func TestGithubParserReadsTrivyActionAsItsCommand(t *testing.T) {
	artifact := parseOne(t, "on: pull_request\njobs:\n  scan:\n    runs-on: x\n    steps:\n      - uses: aquasecurity/trivy-action@v0.36.0\n      - uses: aquasecurity/trivy-action@v0.36.0\n        with:\n          scan-type: config\n          exit-code: '1'\n      - uses: aquasecurity/trivy-action@v0.36.0\n        with:\n          scan-type: fs\n          scanners: secret\n          format: sarif\n      - uses: aquasecurity/trivy-action@v0.36.0\n        with:\n          scan-type: ${{ matrix.scan-type }}\n      - uses: aquasecurity/trivy-action@v0.36.0\n        with:\n          scan-type: fs\n          trivy-config: ci/trivy.yaml\n")
	var runs []string
	for _, job := range artifact.Jobs {
		runs = append(runs, job.Run)
	}
	assert.Equal(t, []string{"trivy image", "trivy config --exit-code 1", "trivy fs --scanners secret --format sarif", "trivy image", "trivy fs --config ci/trivy.yaml"}, runs, "an expression is taken as the default")
}

func TestGithubParserReadsCodeQLInitAsTheDatabaseItCreates(t *testing.T) {
	artifact := parseOne(t, "on: pull_request\njobs:\n  scan:\n    runs-on: x\n    steps:\n      - uses: github/codeql-action/init@v4\n        with:\n          languages: actions\n      - uses: github/codeql-action/init@v4\n        with:\n          languages: [go, 'actions']\n      - uses: github/codeql-action/init@v4\n        with:\n          languages: javascript-typescript, python\n      - uses: github/codeql-action/init@v4\n        with:\n          languages: ${{ matrix.language }}\n      - uses: github/codeql-action/init@v4\n      - uses: github/codeql-action/analyze@v4\n")
	var runs []string
	for _, job := range artifact.Jobs {
		runs = append(runs, job.Run)
	}
	assert.Equal(t, []string{"codeql database create --language=actions", "codeql database create --language=go,actions",
		"codeql database create --language=javascript-typescript,python", "codeql database create", "codeql database create", ""}, runs,
		"an expression, or no languages, says nothing")
}

func TestGithubParserReadsPypiPublishAsItsUpload(t *testing.T) {
	artifact := parseOne(t, "on: release\njobs:\n  publish:\n    runs-on: x\n    steps:\n"+
		"      - uses: pypa/gh-action-pypi-publish@release/v1\n"+
		"      - uses: pypa/gh-action-pypi-publish@release/v1\n        with:\n          attestations: true\n          repository-url: https://test.pypi.org/legacy/\n"+
		"      - uses: pypa/gh-action-pypi-publish@release/v1\n        with:\n          attestations: false\n"+
		"      - uses: pypa/gh-action-pypi-publish@release/v1\n        with:\n          password: ${{ secrets.PYPI_TOKEN }}\n"+
		"      - uses: pypa/gh-action-pypi-publish@release/v1\n        with:\n          user: alice\n"+
		"      - uses: pypa/gh-action-pypi-publish@release/v1\n        with:\n          repository_url: https://pkgs.example.com/simple/\n"+
		"      - uses: pypa/gh-action-pypi-publish@release/v1\n        with:\n          attestations: ${{ inputs.attest }}\n")
	var runs []string
	for _, job := range artifact.Jobs {
		runs = append(runs, job.Run)
	}
	assert.Equal(t, []string{"twine upload --attestations", "twine upload --repository-url https://test.pypi.org/legacy/ --attestations",
		"twine upload", "twine upload", "twine upload", "twine upload --repository-url https://pkgs.example.com/simple/", "twine upload"}, runs,
		"only trusted publishing to pypi.org attests")
}

func TestGithubParserReadsPreCommitActionsAsTheirCommand(t *testing.T) {
	artifact := parseOne(t, "on: pull_request\njobs:\n  hooks:\n    runs-on: x\n    steps:\n      - uses: pre-commit/action@v3.0.1\n      - uses: pre-commit/action@v3.0.1\n        with:\n          extra_args: --all-files zizmor\n      - uses: j178/prek-action@v1\n      - uses: j178/prek-action@v1\n        with:\n          extra-args: --all-files actionlint\n      - uses: j178/prek-action@v1\n        with:\n          install-only: 'true'\n")
	var runs []string
	for _, job := range artifact.Jobs {
		runs = append(runs, job.Run)
	}
	assert.Equal(t, []string{"pre-commit run --all-files", "pre-commit run --all-files zizmor", "prek run --all-files", "prek run --all-files actionlint", ""}, runs)
}

func TestGithubParserReadsPullRequestFilters(t *testing.T) {
	artifact := parseOne(t, "on:\n  pull_request:\n    types: [opened, closed]\n    branches-ignore: [docs/**]\n  push:\n    branches: [main]\njobs:\n  a:\n    runs-on: x\n    steps:\n      - run: echo\n")
	assert.Equal(t, []models.Trigger{
		{Event: "pull_request", IgnoredBranches: []string{"docs/**"}, Types: []string{"opened", "closed"}},
		{Event: "push", Branches: []string{"main"}},
	}, artifact.Triggers)
}

// One entry the scan cannot read used to abort it; like invalid YAML, it is
// skipped with the reason, and the other workflows are still read.
func TestParseSkipsWorkflowsItCannotRead(t *testing.T) {
	root := workflows(t, map[string]string{"lint.yml": "on: pull_request\njobs:\n  lint:\n    steps:\n      - run: golangci-lint run\n"})
	dir := filepath.Join(root, ".github", "workflows")
	require.NoError(t, os.Symlink("/nonexistent/x.yml", filepath.Join(dir, "dangling.yml")))
	require.NoError(t, os.Symlink("loop.yml", filepath.Join(dir, "loop.yml")))
	require.NoError(t, os.Mkdir(filepath.Join(root, "adir"), 0o755))
	require.NoError(t, os.Symlink(filepath.Join(root, "adir"), filepath.Join(dir, "dir.yml")))
	locked := filepath.Join(dir, "locked.yml")
	require.NoError(t, os.WriteFile(locked, []byte("on: push\n"), 0o000))

	artifacts, err := parser.NewGithubParser().Parse(root)
	require.NoError(t, err)
	reasons := map[string]string{}
	for _, a := range artifacts {
		reasons[filepath.Base(a.Location)] = a.Skipped
	}
	assert.Empty(t, reasons["lint.yml"])
	for _, name := range []string{"dangling.yml", "loop.yml", "dir.yml"} {
		assert.Contains(t, reasons[name], "it cannot be read", name)
	}
	testrepo.NeedsPermissions(t)
	assert.Contains(t, reasons["locked.yml"], "permission denied")
}

func compositeRepo(t *testing.T, files map[string]string) []*models.Job {
	t.Helper()
	artifacts, err := parser.NewGithubParser().Parse(testrepo.Write(t, files))
	require.NoError(t, err)
	require.Len(t, artifacts, 1)
	return artifacts[0].Jobs
}

func runs(jobs []*models.Job) []string {
	var found []string
	for _, job := range jobs {
		if job.Run != "" {
			found = append(found, job.Run)
		}
	}
	return found
}

// A local composite action's steps run as part of the step that uses it.
func TestGithubFollowsLocalCompositeActions(t *testing.T) {
	jobs := compositeRepo(t, map[string]string{
		".github/workflows/ci.yml": `on: pull_request
jobs:
  scan:
    runs-on: x
    if: github.event_name == 'pull_request'
    steps:
      - uses: ./.github/actions/scan
        if: always()
        continue-on-error: true
        with:
          config: strict.toml
`,
		".github/actions/scan/action.yml": `inputs:
  config:
    default: .gitleaks.toml
  exit-code:
    default: "1"
runs:
  using: composite
  steps:
    - run: gitleaks detect --config ${{ inputs.config }} --exit-code ${{ inputs.exit-code }}
      shell: bash
      if: runner.os == 'Linux'
    - uses: ./.github/actions/nested
    - uses: aquasecurity/setup-trivy@v0.3.1
      with:
        version: latest
`,
		".github/actions/nested/action.yaml": "runs:\n  using: composite\n  steps:\n    - run: semgrep ci\n      shell: bash\n",
	})

	assert.Equal(t, []string{"gitleaks detect --config strict.toml --exit-code 1", "semgrep ci"}, runs(jobs),
		"inputs come from the caller's with:, else their defaults, and nested actions are followed")
	gitleaks := jobs[0]
	assert.Equal(t, "scan", gitleaks.Name)
	assert.True(t, gitleaks.ContinueOnError, "the calling step's continue-on-error carries over")
	assert.Equal(t, "always() && runner.os == 'Linux'", gitleaks.If)
	assert.Equal(t, "github.event_name == 'pull_request'", gitleaks.JobIf)
	assert.Empty(t, gitleaks.With)
	packages := map[string]string{}
	for _, job := range jobs {
		if job.Package != "" {
			packages[job.Package] = job.Version
		}
	}
	assert.Equal(t, map[string]string{"aquasecurity/setup-trivy": "v0.3.1", "./.github/actions/nested": "", "./.github/actions/scan": ""}, packages)
}

func TestGithubCompositeReraisedFailure(t *testing.T) {
	jobs := compositeRepo(t, map[string]string{
		".github/workflows/ci.yml": "on: pull_request\njobs:\n  scan:\n    steps:\n      - uses: ./.github/actions/scan\n",
		".github/actions/scan/action.yml": `runs:
  using: composite
  steps:
    - id: trivy
      run: trivy fs --exit-code 1 .
      shell: bash
      continue-on-error: true
    - if: steps.trivy.outcome == 'failure'
      run: exit 1
      shell: bash
`,
	})
	assert.False(t, jobs[0].ContinueOnError)
}

// A disabled workflow never runs on its own triggers, but still runs when an
// enabled workflow calls it, and calls nothing itself.
func TestGithubDisabledWorkflowsRunOnlyWhenCalled(t *testing.T) {
	artifacts, err := parser.NewGithubParser().Parse(testrepo.Write(t, map[string]string{
		models.DisabledWorkflowsFile:   ".github/workflows/old.yml\n.github/workflows/lib.yml\n.github/workflows/legacy.yml\n",
		".github/workflows/old.yml":    "on: pull_request\njobs:\n  scan:\n    runs-on: x\n    steps:\n      - run: gitleaks detect\n",
		".github/workflows/lib.yml":    "on: [workflow_call, push]\njobs:\n  scan:\n    runs-on: x\n    steps:\n      - run: semgrep ci\n",
		".github/workflows/ci.yml":     "on: pull_request\njobs:\n  call:\n    uses: ./.github/workflows/lib.yml\n",
		".github/workflows/legacy.yml": "on: pull_request\njobs:\n  call:\n    uses: ./.github/workflows/shared.yml\n",
		".github/workflows/shared.yml": "on: workflow_call\njobs:\n  scan:\n    runs-on: x\n    steps:\n      - run: trivy fs .\n",
	}))
	require.NoError(t, err)
	byFile := map[string]*models.Artifact{}
	for _, a := range artifacts {
		byFile[filepath.Base(a.Location)] = a
	}
	events := func(a *models.Artifact) []string {
		var found []string
		for _, trigger := range a.Triggers {
			found = append(found, trigger.Event)
		}
		return found
	}

	assert.True(t, byFile["old.yml"].Disabled)
	assert.Empty(t, events(byFile["old.yml"]))
	assert.False(t, byFile["lib.yml"].Disabled, "an enabled caller runs it")
	assert.ElementsMatch(t, []string{"workflow_call", "pull_request"}, events(byFile["lib.yml"]), "its own push no longer runs it")
	assert.True(t, byFile["legacy.yml"].Disabled)
	assert.Equal(t, []string{"workflow_call"}, events(byFile["shared.yml"]), "a disabled caller passes on no triggers")
	assert.False(t, byFile["ci.yml"].Disabled)
}

func TestGithubWorkflowsAreEnabledWithoutTheList(t *testing.T) {
	artifacts, err := parser.NewGithubParser().Parse(testrepo.Write(t, map[string]string{
		".github/workflows/old.yml": "on: pull_request\njobs:\n  scan:\n    runs-on: x\n    steps:\n      - run: gitleaks detect\n",
	}))
	require.NoError(t, err)
	require.Len(t, artifacts, 1)
	assert.False(t, artifacts[0].Disabled)
	assert.Len(t, artifacts[0].Triggers, 1)
}

func TestGithubReadsParallelStepGroups(t *testing.T) {
	jobs := compositeRepo(t, map[string]string{
		".github/workflows/ci.yml": `on: pull_request
jobs:
  checks:
    runs-on: x
    steps:
      - uses: actions/checkout@v6
      - parallel:
          - name: Secrets
            run: gitleaks detect
          - name: Shell
            run: shellcheck *.sh
            continue-on-error: true
          - uses: ./.github/actions/lint
      - run: go test ./...
`,
		".github/actions/lint/action.yml": "runs:\n  using: composite\n  steps:\n    - parallel:\n        - run: golangci-lint run\n          shell: bash\n",
	})

	assert.Equal(t, []string{"gitleaks detect", "shellcheck *.sh", "golangci-lint run", "go test ./..."}, runs(jobs))
	ignored := map[string]bool{}
	for _, job := range jobs {
		ignored[job.Run] = job.ContinueOnError
	}
	assert.False(t, ignored["gitleaks detect"])
	assert.True(t, ignored["shellcheck *.sh"], "a step in a group keeps its own continue-on-error")
}

func TestGithubReadsOnlyCompositeLocalActions(t *testing.T) {
	jobs := compositeRepo(t, map[string]string{
		".github/workflows/ci.yml": `on: pull_request
jobs:
  scan:
    runs-on: x
    steps:
      - uses: ./.github/actions/docker
      - uses: ./.github/actions/missing
      - uses: ./.github/actions/loop
      - uses: ./.github/actions/broken
      - uses: ./../outside
`,
		".github/actions/docker/action.yml": "runs:\n  using: docker\n  image: Dockerfile\n  steps:\n    - run: gitleaks detect\n",
		".github/actions/loop/action.yml":   "runs:\n  using: composite\n  steps:\n    - uses: ./.github/actions/loop\n    - {}\n",
		".github/actions/broken/action.yml": "runs: [\n",
	})
	assert.Empty(t, runs(jobs))
	assert.Len(t, jobs, 5+8, "each uses step, and the self-using action stops at the depth limit")
}

// uv calls its own workflows and actions as $/.github/..., the repository at
// the workflow's commit.
func TestGithubReadsDollarSlashAsTheRepositoryItself(t *testing.T) {
	got := byFile(t, map[string]string{
		"ci.yml":   "on: pull_request\njobs:\n  lint:\n    uses: $/.github/workflows/lint.yml\n",
		"lint.yml": "on: workflow_call\njobs:\n  deny:\n    runs-on: x\n    steps:\n      - run: cargo deny check licenses\n",
	})
	assert.ElementsMatch(t, []string{"workflow_call", "pull_request"}, events(got["lint.yml"]))

	jobs := compositeRepo(t, map[string]string{
		".github/workflows/ci.yml":          "on: pull_request\njobs:\n  scan:\n    runs-on: x\n    steps:\n      - uses: $/.github/actions/scan\n",
		".github/actions/scan/action.yml":   "runs:\n  using: composite\n  steps:\n    - uses: $/.github/actions/nested\n",
		".github/actions/nested/action.yml": "runs:\n  using: composite\n  steps:\n    - run: gitleaks detect\n      shell: bash\n",
	})
	assert.Equal(t, []string{"gitleaks detect"}, runs(jobs))

	odd := byFile(t, map[string]string{"odd.yml": "on: pull_request\njobs:\n  a:\n    uses: {path: x}\n"})
	assert.Contains(t, odd["odd.yml"].Skipped, "not shaped as the CI platform expects", "a uses: that is not a string")
}

// next.js passes its lint command to a reusable build workflow as an input.
func TestReusableWorkflowsGetTheirCallersInputs(t *testing.T) {
	got := byFile(t, map[string]string{
		"lint.yml":  "on: pull_request\njobs:\n  lint:\n    uses: ./.github/workflows/build.yml\n    with:\n      afterBuild: pnpm lint\n      fail: false\n",
		"test.yml":  "on: push\njobs:\n  test:\n    uses: ./.github/workflows/build.yml\n    with:\n      afterBuild: pnpm test\n",
		"build.yml": "on:\n  workflow_call:\n    inputs:\n      afterBuild: {type: string}\n      scanner: {default: gitleaks detect}\n      fail: {default: true}\njobs:\n  build:\n    runs-on: x\n    steps:\n      - run: ${{ inputs.afterBuild }}\n      - run: ${{ inputs.scanner }} --redact\n      - uses: org/scan@v1\n        with:\n          fail-build: ${{ inputs.fail }}\n",
	})
	var runs []string
	var with []string
	for _, job := range got["build.yml"].Jobs {
		if job.Run != "" {
			runs = append(runs, job.Run)
		}
		if job.With != nil {
			with = append(with, job.With["fail-build"])
		}
	}
	assert.ElementsMatch(t, []string{"pnpm lint\npnpm test", "gitleaks detect --redact"}, runs, "each caller's value, else the default")
	assert.Len(t, with, 1)
	assert.ElementsMatch(t, []string{"false", "true"}, strings.Split(with[0], "\n"))

	script := byFile(t, map[string]string{
		"ci.yml":  "on: pull_request\njobs:\n  a:\n    uses: ./.github/workflows/run.yml\n    with:\n      script: |\n        export A=(1, 2)\n        pnpm lint\n",
		"run.yml": "on:\n  workflow_call:\n    inputs:\n      script: {type: string}\njobs:\n  r:\n    runs-on: x\n    steps:\n      - run: ${{ inputs.script }}\n      - run: echo ${{ inputs.script && 'x' || 'y' }}\n      - run: ${{ inputs.missing }}\n",
	})
	runs = nil
	for _, job := range script["run.yml"].Jobs {
		runs = append(runs, job.Run)
	}
	assert.Equal(t, []string{"export A=(1, 2)\npnpm lint\n", "echo ${{ export A=(1, 2)\npnpm lint\n && 'x' || 'y' }}", "${{ inputs.missing }}"}, runs,
		"an expression that is only an input becomes the script itself")
}

func TestGithubEnvLayers(t *testing.T) {
	jobs := compositeRepo(t, map[string]string{
		".github/workflows/ci.yml": `on: pull_request
env:
  LEVEL: workflow
  KEEP: 1
jobs:
  scan:
    env:
      LEVEL: job
    steps:
      - run: trivy fs .
        env:
          LEVEL: step
          ON: true
      - run: grype dir:.
      - uses: ./.github/actions/scan
        env:
          LEVEL: caller
`,
		".github/actions/scan/action.yml": "runs:\n  using: composite\n  steps:\n    - run: semgrep ci\n      shell: bash\n      env:\n        INNER: x\n",
	})
	envs := map[string]map[string]string{}
	for _, job := range jobs {
		if job.Run != "" {
			envs[job.Run] = job.Env
		}
	}
	assert.Equal(t, map[string]string{"LEVEL": "step", "KEEP": "1", "ON": "true"}, envs["trivy fs ."])
	assert.Equal(t, map[string]string{"LEVEL": "job", "KEEP": "1"}, envs["grype dir:."])
	assert.Equal(t, map[string]string{"LEVEL": "caller", "KEEP": "1", "INNER": "x"}, envs["semgrep ci"])

	unread := parseOne(t, `
name: w
on: pull_request
jobs:
  a:
    env: ${{ fromJSON(inputs.env) }}
    steps:
      - run: trivy fs .
        env:
          TRIVY_EXIT_CODE: 1
`)
	assert.Equal(t, map[string]string{"TRIVY_EXIT_CODE": "1"}, unread.Jobs[0].Env)
}

// A run: step starts in its own working-directory, else its job's defaults,
// else the workflow's. ${{ env.NAME }} is put in; any other expression is not
// known, so the step is taken to start in the root.
func TestParseRunStepWorkingDirectory(t *testing.T) {
	tests := []struct {
		name     string
		workflow string
		want     string
	}{
		{"none", `
jobs:
  a:
    steps:
      - run: make lint
`, ""},
		{"workflow defaults", `
defaults:
  run:
    working-directory: web
jobs:
  a:
    steps:
      - run: make lint
`, "web"},
		{"job defaults win over the workflow's", `
defaults:
  run:
    working-directory: web
jobs:
  a:
    defaults:
      run:
        working-directory: api
    steps:
      - run: make lint
`, "api"},
		{"the step's own wins", `
defaults:
  run:
    working-directory: web
jobs:
  a:
    defaults:
      run:
        working-directory: api
    steps:
      - run: make lint
        working-directory: cli
`, "cli"},
		{"env reference", `
env:
  APP: services/app
jobs:
  a:
    steps:
      - run: make lint
        working-directory: ${{ env.APP }}/src
`, "services/app/src"},
		{"job env reference", `
jobs:
  a:
    env:
      APP: services/app
    defaults:
      run:
        working-directory: ${{env.APP}}
    steps:
      - run: make lint
`, "services/app"},
		{"unknown env reference", `
jobs:
  a:
    steps:
      - run: make lint
        working-directory: ${{ env.MISSING }}
`, ""},
		{"other expression", `
jobs:
  a:
    steps:
      - run: make lint
        working-directory: ${{ matrix.dir }}
`, ""},
		{"unreadable defaults", `
defaults: [run]
jobs:
  a:
    steps:
      - run: make lint
`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			artifact := parseOne(t, "name: w\non: push\n"+strings.TrimPrefix(tt.workflow, "\n"))
			require.Len(t, artifact.Jobs, 1)
			assert.Equal(t, "make lint", artifact.Jobs[0].Run)
			assert.Equal(t, tt.want, artifact.Jobs[0].WorkingDirectory)
		})
	}
}
