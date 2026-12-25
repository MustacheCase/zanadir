package grading

import (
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
