package grading

import (
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/internal/testrepo"
	"github.com/MustacheCase/zanadir/matcher"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/rules"
	"github.com/MustacheCase/zanadir/scanner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A package script named after its tool stands for its own command. The
// command that calls the script is not a plain run of the tool, so the
// script's "|| true" decides the grade.
func TestScriptNamedAfterItsToolGradesItsOwnCommand(t *testing.T) {
	for _, tt := range []struct {
		name, script, run string
		want              Verdict
	}{
		{"swallowed script", `"eslint": "eslint . || true"`, "npm run eslint", Advisory},
		{"enforcing script", `"eslint": "eslint ."`, "npm run eslint", Enforcing},
		{"yarn swallowed", `"eslint": "eslint . || true"`, "yarn eslint", Advisory},
		{"bun swallowed", `"eslint": "eslint . || true"`, "bun run eslint", Advisory},
		{"lint script still advisory", `"lint": "eslint . || true"`, "npm run lint", Advisory},
		{"lint script after a longer name", `"lint": "eslint . || true"`, "npm run lint:fix && npm run lint", Advisory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := testrepo.Write(t, map[string]string{
				"package.json":             "{\n  \"scripts\": {\n    " + tt.script + "\n  }\n}\n",
				".github/workflows/ci.yml": "on: pull_request\njobs:\n  check:\n    steps:\n      - run: " + tt.run + "\n",
			})
			artifacts, err := scanner.NewRepositoryScanner().Scan(dir)
			require.NoError(t, err)
			require.NotEmpty(t, artifacts)
			require.NotEmpty(t, artifacts[0].Jobs)
			require.NotEmpty(t, artifacts[0].Jobs[0].Followed)
			rs, err := rules.NewRulesService()
			require.NoError(t, err)

			var findings []*matcher.Finding
			for _, c := range models.CategoryTitles {
				findings = append(findings, matcher.NewMatchService().Match(artifacts, rs.GetCategoryRules(c))...)
			}
			assert.Equal(t, tt.want, ByCategory(findings, nil)["Linter"].Verdict)
		})
	}
}

// turbo run test expands to every workspace package's test script. The
// report has to name pytest even when another package runs vitest (#916).
func TestTurboWorkspaceTestsReportPytest(t *testing.T) {
	rs, err := rules.NewRulesService()
	require.NoError(t, err)
	for _, tt := range []struct {
		name, suffix string
		want         Verdict
	}{
		{"failures block the build", "", Enforcing},
		{"both scripts swallow failures", " || true", Advisory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := testrepo.Write(t, map[string]string{
				"package.json": `{
  "workspaces": ["packages/*"],
  "scripts": {"test": "turbo run test"}
}`,
				"packages/web/package.json": `{"name": "web", "scripts": {"test": "vitest run` + tt.suffix + `"}}`,
				"packages/api/package.json": `{"name": "api", "scripts": {"test": "uv run pytest tests/` + tt.suffix + `"}}`,
				".github/workflows/ci.yml":  "on: pull_request\njobs:\n  check:\n    steps:\n      - run: bun run test\n",
			})
			artifacts, err := scanner.NewRepositoryScanner().Scan(dir)
			require.NoError(t, err)

			findings := matcher.NewMatchService().Match(artifacts, rs.GetCategoryRules(models.UnitTests))
			assessment := ByCategory(findings, nil)["Unit Tests"]
			assert.Equal(t, tt.want, assessment.Verdict)
			var tools []string
			for _, tool := range assessment.Tools {
				tools = append(tools, tool.Name)
				assert.Equal(t, tt.want, tool.Verdict, tool.Name)
			}
			assert.ElementsMatch(t, []string{"pytest", "vitest"}, tools)
		})
	}
}

func TestFollowedTestWrappersKeepUnitTestCoverage(t *testing.T) {
	for _, tt := range []struct {
		name, config, run string
	}{
		{"npm test", "package.json", "npm test"},
		{"tox", "tox.ini", "tox"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{
				".github/workflows/ci.yml": "on: pull_request\njobs:\n  check:\n    steps:\n      - run: " + tt.run + "\n",
			}
			if tt.config == "package.json" {
				files[tt.config] = "{\n  \"scripts\": {\n    \"test\": \"node scripts/runner.js\"\n  }\n}\n"
			} else {
				files[tt.config] = "[testenv]\ncommands = python -m custom_runner\n"
			}
			dir := testrepo.Write(t, files)
			artifacts, err := scanner.NewRepositoryScanner().Scan(dir)
			require.NoError(t, err)
			rs, err := rules.NewRulesService()
			require.NoError(t, err)

			var findings []*matcher.Finding
			for _, c := range models.CategoryTitles {
				findings = append(findings, matcher.NewMatchService().Match(artifacts, rs.GetCategoryRules(c))...)
			}
			assert.Equal(t, Enforcing, ByCategory(findings, nil)["Unit Tests"].Verdict)
		})
	}
}

func TestRepositoryGradesTurborepoTestTasks(t *testing.T) {
	rs, err := rules.NewRulesService()
	require.NoError(t, err)
	unitTests := rs.GetCategoryRules(models.UnitTests)
	for _, tt := range []struct {
		run  string
		want Verdict
	}{
		{"turbo run test", Advisory},
		{"pnpm turbo run test", Advisory},
		{"turbo run --filter=app test", Advisory},
		{"turbo run --log-file --filter=app test:unit", Enforcing},
		{"turbo run --log-file --filter app test:unit", Enforcing},
		{"turbo run --no-cache --env-mode loose test:unit", Enforcing},
		{"turbo run --ui stream --cache local:rw --log-order grouped test:unit", Enforcing},
		{"turbo run --force true --summarize --no-daemon test:unit || true", Advisory},
		{"turbo run --no-cache --env-mode loose test", Advisory},
		{"turbo run --env-mode --filter app test:unit", Enforcing},
		{"turbo run --force test", ""},
		{"turbo run --summarize test", ""},
		{"turbo run --no-cache --filter test", ""},
		{"turbo --ui stream prune test --docker", ""},
		{"turbo run test:browser", Advisory},
		{"turbo run test:unit", Enforcing},
		{"turbo run test:browser; turbo run test:unit || true", Advisory},
		{"turbo run test:browser; turbo run test:unit", Enforcing},
		{"turbo run build --log-file test", ""},
		{"turbo run build --log-file -- test", ""},
		{"turbo prune test --docker", ""},
		{"turbo --cwd . prune test --docker", ""},
		{"turbo watch test", ""},
		{"turbo run test --dry=json", ""},
		{"turbo run test --log-file --dry=json", ""},
		{"turbo run --dry-run test", ""},
		{"turbo run test --graph", ""},
		{"turbo run test --graph=tasks.html", ""},
		{"turbo run test --help", ""},
		{"turbo help test", ""},
		{"git diff -- packages/turbo test", ""},
		{"turbo run build --filter test", ""},
		{"turbo run build -- test", ""},
	} {
		t.Run(tt.run, func(t *testing.T) {
			dir := testrepo.Write(t, map[string]string{
				"package.json":              `{"private": true, "workspaces": ["packages/*"]}`,
				"turbo.json":                `{"tasks": {"test": {}, "test:unit": {}, "test:browser": {}, "build": {}, "app": {}}}`,
				"packages/app/package.json": `{"name": "app", "scripts": {"test": "jest || true", "test:unit": "node run-tests.js", "test:browser": "cypress run || true", "app": "jest || true"}}`,
				".github/workflows/ci.yml":  "on: pull_request\njobs:\n  check:\n    steps:\n      - run: " + tt.run + "\n",
			})
			artifacts, err := scanner.NewRepositoryScanner().Scan(dir)
			require.NoError(t, err)
			findings := matcher.NewMatchService().Match(artifacts, unitTests)
			assert.Equal(t, tt.want, ByCategory(findings, nil)["Unit Tests"].Verdict)
		})
	}
}

// dhth/hours runs its linters, govulncheck and actionlint as mise tasks (#942).
func TestMiseTasksGradeLikeTheirCommands(t *testing.T) {
	rs, err := rules.NewRulesService()
	require.NoError(t, err)
	for _, tt := range []struct {
		name, suffix string
		want         Verdict
	}{
		{"enforcing", "", Enforcing},
		{"swallowed", " || true", Advisory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := testrepo.Write(t, map[string]string{
				"go.mod": "module example.com/hours\n\ngo 1.26\n",
				"mise.toml": "[tasks.lint]\nrun = \"golangci-lint run\"\n\n[tasks.vulncheck]\nrun = \"govulncheck ./...\"\n\n" +
					"[tasks.\"lint:actions\"]\nrun = \"actionlint\"\n",
				".github/workflows/ci.yml": "on: pull_request\njobs:\n  check:\n    steps:\n" +
					"      - run: mise run lint" + tt.suffix + "\n      - run: mise run vulncheck" + tt.suffix + "\n" +
					"      - run: mise run lint:actions" + tt.suffix + "\n",
			})
			artifacts, err := scanner.NewRepositoryScanner().Scan(dir)
			require.NoError(t, err)
			var findings []*matcher.Finding
			for _, c := range models.CategoryTitles {
				findings = append(findings, matcher.NewMatchService().Match(artifacts, rs.GetCategoryRules(c))...)
			}
			verdicts := ByCategory(findings, nil)
			for _, category := range []string{"Linter", "SCA", "Workflow Security"} {
				assert.Equal(t, tt.want, verdicts[category].Verdict, category)
			}
		})
	}
}

// A script's re-raise decides whether the script fails. What the step does
// with the script's exit status decides whether the step does (#969).
func TestASwallowedScriptCallIsAdvisoryWhateverTheScriptRaises(t *testing.T) {
	rs, err := rules.NewRulesService()
	require.NoError(t, err)
	const collects = "set -euo pipefail\nfailed=()\nscan() { local name=$1; shift\n  govulncheck \"$@\" || failed+=(\"$name\")\n}\n" +
		"scan root ./...\nif ((${#failed[@]})); then echo \"Vulnerable: ${failed[*]}\" >&2; exit 1; fi\n"
	files := map[string]string{
		"scripts/check.sh":     "#!/usr/bin/env bash\n" + collects,
		"scripts/loose.sh":     "failed=()\ngovulncheck ./... || failed+=(root)\nif ((${#failed[@]})); then exit 1; fi\necho done\n",
		"scripts/plain.sh":     "set -e\ngovulncheck ./...\n",
		"scripts/condition.sh": "set -e\nfailed=0\nif ! govulncheck ./...; then failed=1; fi\nexit $failed\n",
		"scripts/exits.sh":     "set -e\nif ! govulncheck ./...; then exit 1; fi\n",
		"scripts/other.sh":     "set -e\ntest -f go.sum || exit 1\n",
		"scripts/ignores.sh":   "set -e\nbash scripts/check.sh || true\n",
		"scripts/relaxed.sh":   "set +e\necho start\ngovulncheck ./...\n",
		"scripts/asks.sh":      "set -e\nfailed=0\nif ! bash scripts/exits.sh; then\n  failed=1\nfi\nexit $failed\n",
		"scripts/raises.sh":    "set -e\ngovulncheck ./... || {\n  echo vulnerable\n  exit 1\n}\n",
		"scripts/group.sh":     "set -e\nbash scripts/check.sh || {\n  echo vulnerable\n  exit 1\n}\n",
		"scripts/quoted.sh":    "set -e\ndocker run --rm node:22 sh -c '\n  npm ci\n  npm test || exit 1'\ngovulncheck ./...\n",
		"scripts/all.sh":       "set -e\nfailed=()\nbash scripts/check.sh || failed+=(check)\nif ((${#failed[@]})); then exit 1; fi\n",
	}
	for _, tt := range []struct {
		name string
		run  []string
		want Verdict
	}{
		{"collected and raised", []string{"bash scripts/check.sh"}, Enforcing},
		{"swallowed by the step", []string{"bash scripts/check.sh || true"}, Advisory},
		{"swallowed with exit 0", []string{"bash scripts/check.sh || exit 0"}, Advisory},
		{"raised by a bare exit", []string{"bash scripts/check.sh || exit"}, Enforcing},
		{"a condition that exits 0", []string{"if ! bash scripts/check.sh; then exit 0; fi"}, Advisory},
		{"exit 0 on success only", []string{"if bash scripts/check.sh; then exit 0; fi", "exit 1"}, Enforcing},
		{"swallowed on the last line", []string{"go version", "bash scripts/check.sh || true"}, Advisory},
		{"swallowed with an echo", []string{"./scripts/check.sh || echo ignored"}, Advisory},
		{"swallowed by a condition", []string{"if bash scripts/check.sh; then echo ok; fi"}, Advisory},
		{"plain script swallowed", []string{"bash scripts/plain.sh || true"}, Advisory},
		{"condition collected", []string{"bash scripts/condition.sh"}, Enforcing},
		{"condition collected, swallowed", []string{"bash scripts/condition.sh || true"}, Advisory},
		{"condition exits", []string{"bash scripts/exits.sh"}, Enforcing},
		{"condition exits, swallowed", []string{"bash scripts/exits.sh || true"}, Advisory},
		{"a later script's exit is not this one's", []string{"bash scripts/check.sh || true", "bash scripts/other.sh"}, Advisory},
		{"raised again by the step", []string{"bash scripts/check.sh || exit 1"}, Enforcing},
		{"collected by the step", []string{"failed=0", "bash scripts/check.sh || failed=1", "exit $failed"}, Enforcing},
		{"collected without errexit", []string{"bash scripts/loose.sh"}, Enforcing},
		{"without errexit, swallowed", []string{"bash scripts/loose.sh || true"}, Advisory},
		{"collected by the calling script", []string{"bash scripts/all.sh"}, Enforcing},
		{"collected by the calling script, swallowed", []string{"bash scripts/all.sh || true"}, Advisory},
		{"swallowed by the calling script", []string{"bash scripts/ignores.sh"}, Advisory},
		{"raised by a group", []string{"bash scripts/raises.sh"}, Enforcing},
		{"raised by a group, swallowed", []string{"bash scripts/raises.sh || true"}, Advisory},
		{"raised by a group in the calling script", []string{"bash scripts/group.sh"}, Enforcing},
		{"collected in a group by the step", []string{"failed=0", "bash scripts/check.sh || { echo bad; failed=1; }", "exit $failed"}, Enforcing},
		{"counted by the step", []string{"failed=0", "bash scripts/check.sh || failed=$((failed + 1))", "exit $failed"}, Enforcing},
		{"raised on the next line", []string{"bash scripts/check.sh ||", "  exit 1"}, Enforcing},
		{"a sourced script exits the step", []string{"source scripts/check.sh || true"}, Enforcing},
		{"a dotted script exits the step", []string{". scripts/check.sh || true"}, Enforcing},
		{"a later call can fail", []string{"bash scripts/check.sh --quick || true", "bash scripts/check.sh --all"}, Enforcing},
		{"an earlier call can fail", []string{"bash scripts/relaxed.sh --all", "bash scripts/relaxed.sh --report || true"}, Enforcing},
		{"a condition collected by the calling script", []string{"bash scripts/asks.sh"}, Enforcing},
		{"a condition collected by the calling script, swallowed", []string{"bash scripts/asks.sh || true"}, Advisory},
		{"a condition collected by the step", []string{"failed=0", "if ! bash scripts/exits.sh; then failed=1; fi", `[ "$failed" -eq 0 ]`}, Enforcing},
		{"a swallowed exit does not raise the step's own failure", []string{"govulncheck ./... || failed+=(x)", "bash scripts/other.sh || true"}, Advisory},
		{"after a quoted command, swallowed", []string{"bash scripts/quoted.sh || true"}, Advisory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files[".github/workflows/ci.yml"] = "on: pull_request\njobs:\n  security:\n    steps:\n      - run: |\n          " +
				strings.Join(tt.run, "\n          ") + "\n"
			artifacts, err := scanner.NewRepositoryScanner().Scan(testrepo.Write(t, files))
			require.NoError(t, err)
			findings := matcher.NewMatchService().Match(artifacts, rs.GetCategoryRules(models.SCA))
			assert.Equal(t, tt.want, ByCategory(findings, nil)["SCA"].Verdict)
		})
	}
}

func TestTaskfileStaticVarGradesLinter(t *testing.T) {
	dir := testrepo.Write(t, map[string]string{
		".github/workflows/ci.yml": "on: pull_request\njobs:\n  check:\n    steps:\n      - run: make lint\n",
		"Makefile":                 "%:\n\t.tool/task $@\n",
		"Taskfile.yml": `version: '3'
vars:
  TOOL_DIR: .tool
  GOLANGCI_LINT: '{{ .TOOL_DIR }}/golangci-lint'
tasks:
  lint:
    cmds: ['{{ .GOLANGCI_LINT }} run --tests=false']
`,
	})
	artifacts, err := scanner.NewRepositoryScanner().Scan(dir)
	require.NoError(t, err)
	rs, err := rules.NewRulesService()
	require.NoError(t, err)
	findings := matcher.NewMatchService().Match(artifacts, rs.GetCategoryRules(models.Linter))
	assert.Equal(t, Enforcing, ByCategory(findings, nil)["Linter"].Verdict)
}
