package wrapper_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func nodeRepo() map[string]string {
	return map[string]string{
		"package.json": `{"name": "root", "workspaces": ["packages/*", "!packages/skipped", "../outside/*"],
			"scripts": {"prelint": "echo pre", "lint": "eslint . && npm run types", "postlint": "echo post",
				"types": "tsc --noEmit", "test": "vitest run", "loop": "npm run loop", "ci": "turbo run check"}}`,
		"packages/web/package.json":     `{"name": "@acme/web", "scripts": {"lint": "next lint", "check": "biome check ."}}`,
		"packages/api/package.json":     `{"name": "api", "scripts": {"lint": "oxlint", "test": "jest"}}`,
		"packages/skipped/package.json": `{"name": "skipped", "scripts": {"lint": "never"}}`,
		"packages/notes/README.md":      "not a package",
	}
}

func TestNpmRunsPackageScripts(t *testing.T) {
	files := nodeRepo()
	// npm appends what follows -- to the script, as a shell would see it.
	assert.Equal(t, []string{"echo pre", "eslint . && npm run types --fix", "tsc --noEmit", "echo post"}, expand(t, files, "npm run lint -- --fix"))
	assert.Equal(t, []string{"vitest run"}, expand(t, files, "npm test"))
	assert.Equal(t, []string{"next lint"}, expand(t, files, "npm run lint -w @acme/web"))
	assert.Equal(t, []string{"oxlint"}, expand(t, files, "npm run lint --workspace=packages/api"))
	assert.ElementsMatch(t, []string{"next lint", "oxlint"}, expand(t, files, "npm run lint --workspaces --if-present"))
	assert.Equal(t, []string{"next lint"}, expand(t, files, "npm --prefix packages/web run lint"))
	assert.Equal(t, []string{"npm run loop"}, expand(t, files, "npm run loop"), "a script that calls itself stops")
	assert.Empty(t, expand(t, files, "npm ci && npm run missing && npm"))
}

// pnpm, yarn and bun pass a script everything after its name.
func TestRunnersPassTrailingArgumentsToTheScript(t *testing.T) {
	files := map[string]string{"package.json": `{"scripts": {"knip": "knip", "lint": "eslint ."}}`}
	assert.Equal(t, []string{"knip --fix"}, expand(t, files, "pnpm knip --fix"))
	assert.Equal(t, []string{"eslint . --max-warnings 0"}, expand(t, files, "pnpm run lint -- --max-warnings 0"))
	assert.Equal(t, []string{"eslint . --fix"}, expand(t, files, "yarn lint --fix"))
	assert.Equal(t, []string{"knip"}, expand(t, files, "npm run knip --fix"), "npm passes only what follows --")
}

func TestYarnPnpmAndBunRunScriptsOrPrograms(t *testing.T) {
	files := nodeRepo()
	files["pnpm-workspace.yaml"] = "packages:\n  - 'packages/**'\n"
	assert.Equal(t, []string{"vitest run"}, expand(t, files, "yarn test"))
	assert.Equal(t, []string{"next lint"}, expand(t, files, "yarn workspace @acme/web lint"))
	assert.ElementsMatch(t, []string{"next lint", "oxlint"}, expand(t, files, "yarn workspaces foreach -A --exclude root run lint"))
	assert.ElementsMatch(t, []string{"jest"}, expand(t, files, "yarn workspaces run test"))
	assert.Empty(t, expand(t, files, "yarn install --frozen-lockfile && yarn && yarn run"))
	assert.Equal(t, []string{"biome check ."}, expand(t, files, "yarn turbo run check"), "with no such script, the program")

	assert.ElementsMatch(t, []string{"next lint", "oxlint"}, expand(t, files, "pnpm -r lint"))
	assert.ElementsMatch(t, []string{"next lint", "oxlint"}, expand(t, files, "pnpm --filter ./packages/** run lint"))
	assert.Equal(t, []string{"jest"}, expand(t, files, "pnpm -C packages/api test"))
	assert.Equal(t, []string{"eslint . && npm run types", "tsc --noEmit"}, expand(t, files, "pnpm lint"), "no pre and post scripts")
	assert.Empty(t, expand(t, files, "pnpm install && pnpm"))

	assert.Equal(t, []string{"oxlint"}, expand(t, files, "bun --cwd packages/api run lint"))
	assert.ElementsMatch(t, []string{"next lint", "oxlint"}, expand(t, files, "bun --filter '*' lint"))
	assert.Empty(t, expand(t, files, "bun test && bun"))
}

func TestMonorepoRunnersRunWorkspaceScripts(t *testing.T) {
	files := nodeRepo()
	files["package.json"] = `{"workspaces": {"packages": ["packages/*"]}, "scripts": {"ci": "turbo run check"}}`
	delete(files, "packages/skipped/package.json")
	assert.ElementsMatch(t, []string{"next lint", "oxlint", "jest"}, expand(t, files, "npx turbo run lint test --filter=...[origin/main]"))
	assert.Equal(t, []string{"biome check ."}, expand(t, files, "turbo check"))
	assert.Equal(t, []string{"turbo run check", "biome check ."}, expand(t, files, "corepack yarn ci"))
	assert.ElementsMatch(t, []string{"next lint", "oxlint"}, expand(t, files, "lerna run lint --scope api"))
	assert.ElementsMatch(t, []string{"next lint", "oxlint", "jest"}, expand(t, files, "nx run-many -t lint,test --parallel"))
	assert.ElementsMatch(t, []string{"next lint", "oxlint"}, expand(t, files, "pnpm exec nx affected --target=lint --base=origin/main"))
	assert.Equal(t, []string{"next lint"}, expand(t, files, "nx run @acme/web:lint:ci"))
	assert.Equal(t, []string{"oxlint"}, expand(t, files, "nx lint api"))
	assert.Equal(t, []string{"oxlint"}, expand(t, files, "nx api:lint"))
	assert.Empty(t, expand(t, files, "nx graph && nx run && nx && lerna bootstrap && turbo"))
	assert.Equal(t, []string{"biome check ."}, expand(t, files, "npx -y turbo check"))
}

// CI often runs a root script whose body is turbo run <task>. That has to
// reach each workspace package's own script, including tools such as pytest
// that never appear in the workflow file (#916).
func TestTurboFollowsWorkspacePackageScripts(t *testing.T) {
	array := map[string]string{
		"package.json":              `{"workspaces": ["packages/*"], "scripts": {"test": "turbo run test", "lint": "turbo run lint"}}`,
		"packages/web/package.json": `{"name": "@acme/web", "scripts": {"test": "vitest run", "lint": "eslint ."}}`,
		"packages/api/package.json": `{"name": "api", "scripts": {"test": "uv run pytest tests/", "lint": "uv run ruff check ."}}`,
	}
	assert.ElementsMatch(t, []string{"turbo run test", "vitest run", "uv run pytest tests/"}, expand(t, array, "bun run test"))
	assert.ElementsMatch(t, []string{"vitest run", "uv run pytest tests/"}, expand(t, array, "turbo run test"))
	assert.ElementsMatch(t, []string{"vitest run", "uv run pytest tests/"}, expand(t, array, "turbo test"))
	assert.ElementsMatch(t, []string{"vitest run", "uv run pytest tests/"}, expand(t, array, "npx turbo run test"))
	assert.ElementsMatch(t, []string{"vitest run", "uv run pytest tests/"}, expand(t, array, "bunx turbo run test"))
	assert.ElementsMatch(t, []string{"vitest run", "uv run pytest tests/"}, expand(t, array, "pnpm turbo run test"))
	assert.ElementsMatch(t, []string{"vitest run", "uv run pytest tests/"}, expand(t, array, "pnpm exec turbo run test --filter=...[origin/main]"))
	assert.Equal(t, []string{"uv run pytest tests/"}, expand(t, array, "turbo run test --filter=api"))
	assert.Equal(t, []string{"vitest run"}, expand(t, array, "turbo run test --filter=@acme/web"))
	assert.Equal(t, []string{"uv run pytest tests/"}, expand(t, array, "turbo run test -F ./packages/api"))
	assert.Equal(t, []string{"uv run pytest tests/"}, expand(t, array, "turbo run test --filter=packages/api"))
	assert.ElementsMatch(t, []string{"vitest run", "uv run pytest tests/"}, expand(t, array, "turbo run test --filter=packages/*"))
	assert.Equal(t, []string{"vitest run"}, expand(t, array, "turbo run test --filter=@acme/*"))
	assert.ElementsMatch(t, []string{"vitest run", "uv run pytest tests/"}, expand(t, array, "turbo run test --filter=api --filter=@acme/web"))
	assert.ElementsMatch(t, []string{"vitest run", "uv run pytest tests/"}, expand(t, array, "turbo run test --filter=missing-pkg"),
		"a filter that names no package keeps every workspace")
	assert.ElementsMatch(t, []string{"vitest run", "uv run pytest tests/"}, expand(t, array, "turbo run test --filter=./"))
	assert.ElementsMatch(t, []string{"vitest run", "uv run pytest tests/"}, expand(t, array, "turbo run test --filter={api}"))
	assert.ElementsMatch(t, []string{"vitest run", "uv run pytest tests/"}, expand(t, array, "turbo run test -- --filter=api"))
	assert.Equal(t, []string{"eslint ."}, expand(t, array, "turbo --cwd packages/web lint"))
	assert.Equal(t, []string{"uv run pytest tests/"}, expand(t, array, "turbo run --log-file --filter api test"))
	assert.Empty(t, expand(t, array, "turbo prune test --docker && turbo watch test && turbo gen workspace && turbo run"))
	assert.Empty(t, expand(t, array, "turbo run test --log-file --dry=json"), "a dry run only prints the plan")
	assert.Empty(t, expand(t, array, "turbo run build --log-file test"), "a log filename does not name a task")
	assert.Empty(t, expand(t, array, "turbo run build --log-file -- test"), "a forwarded argument does not name a task")
	assert.ElementsMatch(t, []string{"turbo run test", "vitest run", "uv run pytest tests/"}, expand(t, array, "npm run test"),
		"a root test script that calls turbo is followed once")

	rootLint := map[string]string{
		"package.json":              `{"workspaces": ["packages/*"], "scripts": {"lint": "eslint ."}}`,
		"packages/web/package.json": `{"name": "web", "scripts": {"lint": "oxlint", "scan": "semgrep scan", "watch": "vitest"}}`,
	}
	assert.Equal(t, []string{"oxlint"}, expand(t, rootLint, "turbo run lint"),
		"turbo does not run the root package script unless it is a root task")
	assert.Equal(t, []string{"semgrep scan"}, expand(t, rootLint, "turbo run scan"))
	assert.Equal(t, []string{"vitest"}, expand(t, rootLint, "turbo run watch"))

	object := map[string]string{
		"package.json":              `{"workspaces": {"packages": ["apps/*", "packages/*"]}, "scripts": {"test": "turbo run test"}}`,
		"apps/docs/package.json":    `{"name": "docs", "scripts": {"test": "vitest run"}}`,
		"packages/lib/package.json": `{"name": "lib", "scripts": {"test": "jest"}}`,
	}
	assert.ElementsMatch(t, []string{"turbo run test", "vitest run", "jest"}, expand(t, object, "bun run test"))

	pnpm := map[string]string{
		"package.json":                               `{"scripts": {"test": "turbo run test"}}`,
		"pnpm-workspace.yaml":                        "packages:\n  - 'packages/**'\n  - 'tools/*'\n",
		"packages/sdk/package.json":                  `{"name": "sdk", "scripts": {"test": "vitest run"}}`,
		"packages/sdk/nested/package.json":           `{"name": "nested", "scripts": {"test": "uv run pytest"}}`,
		"packages/sdk/node_modules/dep/package.json": `{"name": "dep", "scripts": {"test": "echo from-node-modules"}}`,
		"packages/sdk/.git/hooks/package.json":       `{"name": "git-hook", "scripts": {"test": "echo from-git"}}`,
		"tools/lint/package.json":                    `{"name": "lint-tool", "scripts": {"test": "go test ./..."}}`,
	}
	assert.ElementsMatch(t, []string{"turbo run test", "vitest run", "uv run pytest", "go test ./..."}, expand(t, pnpm, "bun run test"))
	assert.Equal(t, []string{"uv run pytest"}, expand(t, pnpm, "npx turbo run test --filter=nested"))
	assert.NotContains(t, expand(t, pnpm, "turbo run test"), "echo from-node-modules")
	assert.NotContains(t, expand(t, pnpm, "turbo run test"), "echo from-git")

	star := map[string]string{
		"package.json":                  `{"workspaces": ["packages/**", "no-such/**", "!**/skipped"], "scripts": {"test": "turbo run test"}}`,
		"packages/web/package.json":     `{"name": "web", "scripts": {"test": "vitest run"}}`,
		"packages/web/README.md":        "not a package",
		"packages/skipped/package.json": `{"name": "skipped", "scripts": {"test": "never"}}`,
	}
	assert.Equal(t, []string{"vitest run"}, expand(t, star, "turbo run test"))

	missing := map[string]string{
		"package.json":              `{"workspaces": ["packages/*"], "scripts": {"test": "turbo run test"}}`,
		"packages/web/package.json": `{"name": "web", "scripts": {"lint": "eslint ."}}`,
		"packages/api/package.json": `{"name": "api", "scripts": {"test": "pytest"}}`,
	}
	assert.ElementsMatch(t, []string{"turbo run test", "pytest"}, expand(t, missing, "npm run test"))

	cycle := map[string]string{
		"package.json":              `{"workspaces": ["packages/*"], "scripts": {"test": "turbo run test"}}`,
		"packages/web/package.json": `{"name": "web", "scripts": {"test": "turbo run test"}}`,
	}
	assert.Equal(t, []string{"turbo run test", "turbo run test"}, expand(t, cycle, "npm run test"),
		"a workspace script that calls turbo again stops")
}

func TestPackageScriptsWithoutAPackage(t *testing.T) {
	assert.Empty(t, expand(t, map[string]string{"package.json": "not json"}, "npm run lint && yarn workspaces run lint"))
	assert.Empty(t, expand(t, map[string]string{"pnpm-workspace.yaml": ": not yaml"}, "pnpm -r lint && yarn workspace web lint"))
}

// next.js lints with run-p "lint-eslint ." and preact with run-s oxlint tsc.
func TestNpmRunAllRunsScriptsByNameOrGlob(t *testing.T) {
	files := map[string]string{"package.json": `{"scripts": {"lint-eslint": "eslint", "lint:css": "stylelint .", "lint:js:strict": "oxlint",
		"lint:md": "markdownlint .", "pretest": "echo pre", "test": "vitest run", "types": "tsc"}}`}
	assert.Equal(t, []string{"eslint", "tsc"}, expand(t, files, `run-p prettier-check "lint-eslint ." types`))
	assert.Equal(t, []string{"stylelint .", "markdownlint ."}, expand(t, files, "run-s lint:*"))
	assert.Equal(t, []string{"stylelint .", "oxlint", "markdownlint ."}, expand(t, files, "npm-run-all --max-parallel 2 -p lint:**"))
	assert.Equal(t, []string{"echo pre", "vitest run"}, expand(t, files, "npm-run-all -c test"))
	assert.Equal(t, []string{"stylelint .", "markdownlint ."}, expand(t, files, "run-p --continue-on-error lint:*"))
	assert.Empty(t, expand(t, map[string]string{}, "run-p lint"))
}

func TestPublishConfigProvenanceSignsThePublish(t *testing.T) {
	files := map[string]string{
		"package.json":            `{"workspaces": ["packages/*"], "scripts": {"release": "changeset publish"}}`,
		"packages/a/package.json": `{"name": "a", "publishConfig": {"access": "public", "provenance": true}}`,
		"packages/b/package.json": `{"name": "b", "publishConfig": {"provenance": false}}`,
		"packages/c/package.json": `{"name": "c", "publishConfig": "bad", "scripts": {"lint": "eslint ."}}`,
	}
	signed := []string{"npm publish --provenance"}
	assert.Equal(t, []string{"changeset publish", "npm publish --provenance"}, expand(t, files, "npm run release"))
	assert.Equal(t, signed, expand(t, files, "npx changeset publish"))
	assert.Equal(t, signed, expand(t, files, "npm publish --workspaces"))
	assert.Equal(t, signed, expand(t, files, "npm publish -w a"))
	assert.Equal(t, signed, expand(t, files, "pnpm -r publish"))
	assert.Equal(t, signed, expand(t, files, "yarn workspaces foreach npm publish"))
	assert.Equal(t, signed, expand(t, files, "cd packages/a && yarn npm publish"))
	assert.Empty(t, expand(t, files, "npm publish"), "the root package doesn't set it")
	assert.Empty(t, expand(t, files, "npm publish -w a --provenance=false"))
	assert.Empty(t, expand(t, files, "pnpm publish -C packages/b"))
	assert.Equal(t, []string{"eslint ."}, expand(t, files, "npm run lint -w c"), "a malformed publishConfig keeps the scripts")
}
