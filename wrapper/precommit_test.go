package wrapper_test

import (
	"testing"

	"github.com/MustacheCase/zanadir/wrapper"
	"github.com/stretchr/testify/assert"
)

const precommitConfig = `default_stages: [pre-commit, manual]
repos:
  - repo: https://github.com/gitleaks/gitleaks
    rev: v8.30.1
    hooks:
      - id: gitleaks
  - repo: https://github.com/woodruffw/zizmor-pre-commit
    rev: v1.31.1
    hooks:
      - id: zizmor
        args: [--min-severity, medium]
  - repo: https://github.com/compilerla/conventional-pre-commit
    rev: v4.0.0
    hooks:
      - id: conventional-pre-commit
        stages: [commit-msg]
  - repo: local
    hooks:
      - id: lint
        name: lint
        entry: make lint
        language: system
      - id: slow-scan
        entry: semgrep ci
        language: system
        stages: [manual]
      - id: old-stage-name
        entry: actionlint
        language: system
        stages: [commit]
`

// hooked marks lines as a pre-commit hook's.
func hooked(lines ...string) []string {
	for i, line := range lines {
		lines[i] = wrapper.HookMark + line
	}
	return lines
}

func TestPreCommitFollowsHooks(t *testing.T) {
	files := map[string]string{".pre-commit-config.yaml": precommitConfig, "Makefile": "lint:\n\tgolangci-lint run\n"}

	assert.Equal(t, hooked("gitleaks", "zizmor --min-severity medium", "make lint", "golangci-lint run", "actionlint"),
		expand(t, files, "pre-commit run --all-files"), "commit-msg and manual hooks do not run by default")
	assert.Equal(t, hooked("gitleaks", "zizmor --min-severity medium", "make lint", "golangci-lint run", "semgrep ci"),
		expand(t, files, "prek run --hook-stage manual --all-files"))
	assert.Len(t, expand(t, files, "prek run --hook-stage=manual"), 5)
	assert.Equal(t, hooked("zizmor --min-severity medium"), expand(t, files, "prek run --show-diff-on-failure --all-files zizmor"),
		"hook ids on the command line run only those hooks")
	assert.Equal(t, hooked("gitleaks"), expand(t, files, "pre-commit run gitleaks --from-ref origin/main --to-ref HEAD"))
	assert.Equal(t, hooked("gitleaks", "zizmor --min-severity medium", "make lint", "golangci-lint run", "actionlint"),
		expand(t, files, "pre-commit run --files a.py b.py"), "--files lists files, not hooks")
}

func TestPreCommitReadsTheConfigItIsGiven(t *testing.T) {
	files := map[string]string{"ci/hooks.yml": "repos:\n  - repo: local\n    hooks:\n      - id: secrets\n        entry: trufflehog git file://.\n"}
	assert.Equal(t, hooked("trufflehog git file://."), expand(t, files, "pre-commit run -c ci/hooks.yml --all-files"))
	assert.Equal(t, hooked("trufflehog git file://."), expand(t, files, "pre-commit run --config=ci/hooks.yml"))
}

func TestPreCommitNeedsARunAndAConfig(t *testing.T) {
	files := map[string]string{".pre-commit-config.yaml": precommitConfig}
	assert.Nil(t, expand(t, files, "pre-commit install"))
	assert.Nil(t, expand(t, files, "pre-commit"))
	assert.Nil(t, expand(t, map[string]string{"README.md": ""}, "pre-commit run --all-files"))
	assert.Nil(t, expand(t, map[string]string{".pre-commit-config.yaml": "repos: [\n"}, "pre-commit run --all-files"))
	assert.Nil(t, expand(t, files, "pre-commit run -c ../outside.yaml"))
}

// pre-commit fails a hook that changes a file, so a formatter's hook fails as
// if it checked; a failure ignored around the run is still ignored.
func TestPreCommitMarksWhatHooksRun(t *testing.T) {
	files := map[string]string{
		".pre-commit-config.yaml": "repos:\n  - repo: https://github.com/JohnnyMorganz/StyLua\n    rev: v2.1.0\n    hooks:\n      - id: stylua\n",
		"Makefile":                "fmt:\n\tstylua .\n",
	}
	assert.Equal(t, []string{"ZANADIR_PRECOMMIT_HOOK=1 stylua"}, expand(t, files, "pre-commit run --all-files"))
	assert.Equal(t, []string{"ZANADIR_PRECOMMIT_HOOK=1 stylua || true"}, expand(t, files, "pre-commit run --all-files || true"))
	assert.Equal(t, []string{"stylua ."}, expand(t, files, "make fmt"), "only a hook is marked")
}

// A runner picked into a variable in the same script is expanded before the
// hooks are read, so "${runner[@]}" runs pre-commit as the literal command does.
func TestPreCommitFollowsAVariableRunner(t *testing.T) {
	files := map[string]string{".pre-commit-config.yaml": precommitConfig}
	script := "if [ \"$PYTHON_SETUP\" = true ]; then\n  runner=(uv run --active pre-commit)\nelse\n  runner=(uvx --from pre-commit==4.6.2 pre-commit)\nfi\n\"${runner[@]}\" run --all-files\n"
	reference := expand(t, files, "pre-commit run --all-files")
	assert.NotEmpty(t, reference, "the reference must find hooks")
	assert.Equal(t, reference, expand(t, files, script))
}

// A variable that is written by something other than a literal is not
// expanded, so its old value is never read.
func TestPreCommitForgetsAVariableThatIsWritten(t *testing.T) {
	files := map[string]string{".pre-commit-config.yaml": precommitConfig}
	assert.NotEmpty(t, expand(t, files, "pre-commit run --all-files"))
	assert.Nil(t, expand(t, files, "runner=(pre-commit)\nrunner+=(--all-files)\n\"${runner[@]}\" run --all-files"), "+= is not a literal")
	assert.Nil(t, expand(t, files, "runner=pre-commit\nread runner\n$runner run --all-files"), "read sets it")
	assert.Nil(t, expand(t, files, "runner=pre-commit\nrunner=$(cat tool)\n$runner run --all-files"), "a command substitution is not a literal")
	assert.Nil(t, expand(t, files, "runner=pre-commit\nfor runner in make; do :; done\n$runner run --all-files"), "for sets it")
}

// Branches are not flattened to the last assignment: a use is read only when
// every branch runs the same command.
func TestPreCommitReadsNoBranchThatDiffers(t *testing.T) {
	files := map[string]string{".pre-commit-config.yaml": precommitConfig}
	assert.Nil(t, expand(t, files, "if [ -n \"$X\" ]; then\n  runner=(make lint)\nelse\n  runner=(pre-commit)\nfi\n\"${runner[@]}\" run --all-files"))
	assert.Nil(t, expand(t, files, "runner=(pre-commit)\nif [ -n \"$X\" ]; then\n  runner=(make lint)\nfi\n\"${runner[@]}\" run --all-files"))
}

func TestPreCommitFollowsABareVariableRunner(t *testing.T) {
	files := map[string]string{".pre-commit-config.yaml": precommitConfig}
	reference := expand(t, files, "pre-commit run --all-files")
	assert.NotEmpty(t, reference)
	assert.Equal(t, reference, expand(t, files, "runner=pre-commit\n$runner run --all-files"))
	assert.Equal(t, reference, expand(t, files, "runner=pre-commit\n\"$runner\" run --all-files"))
}

func TestPreCommitReadsAChainedAssignmentAsConditional(t *testing.T) {
	files := map[string]string{".pre-commit-config.yaml": precommitConfig}
	reference := expand(t, files, "pre-commit run --all-files")
	assert.NotEmpty(t, reference)
	assert.Nil(t, expand(t, files, "runner=(make lint)\n[ -n \"$CI\" ] && runner=(pre-commit)\n\"${runner[@]}\" run --all-files"))
	assert.Nil(t, expand(t, files, "runner=(pre-commit)\n[ -n \"$CI\" ] && runner=(make lint)\n\"${runner[@]}\" run --all-files"))
	assert.Nil(t, expand(t, files, "runner=(make lint)\ncommand -v make || runner=(pre-commit)\n\"${runner[@]}\" run --all-files"))
	assert.Equal(t, reference, expand(t, files, "runner=(pre-commit)\ncommand -v pre-commit || runner=(uvx pre-commit)\n\"${runner[@]}\" run --all-files"))
}

// uvx is read through only for pre-commit; its flags with a value are skipped.
func TestUvxReadsPreCommitOnly(t *testing.T) {
	files := map[string]string{".pre-commit-config.yaml": precommitConfig}
	reference := expand(t, files, "pre-commit run --all-files")
	assert.NotEmpty(t, reference)
	assert.Equal(t, reference, expand(t, files, "uvx --from pre-commit==4.6.2 pre-commit run --all-files"))
	assert.Equal(t, reference, expand(t, files, "uvx --with foo --python 3.12 pre-commit run --all-files"))
	assert.Equal(t, reference, expand(t, files, "uvx -p 3.12 pre-commit run --all-files"))
	assert.Equal(t, reference, expand(t, files, "uvx pre-commit@4.6.2 run --all-files"))
	assert.Nil(t, expand(t, files, "uvx ruff check ."), "a tool other than pre-commit is not read through uvx")
	assert.Nil(t, expand(t, files, "uvx --help"), "a uvx with only flags names no tool")
}

// A quoted scalar is read as its value, quotes removed.
func TestPreCommitFollowsAQuotedVariableRunner(t *testing.T) {
	files := map[string]string{".pre-commit-config.yaml": precommitConfig}
	reference := expand(t, files, "pre-commit run --all-files")
	assert.NotEmpty(t, reference)
	assert.Equal(t, reference, expand(t, files, "runner=\"pre-commit\"\n$runner run --all-files"))
	assert.Equal(t, reference, expand(t, files, "runner='pre-commit'\n${runner} run --all-files"))
}

// A later literal at the top level of a script replaces the earlier value.
func TestPreCommitFollowsAReassignedVariable(t *testing.T) {
	files := map[string]string{".pre-commit-config.yaml": precommitConfig}
	reference := expand(t, files, "pre-commit run --all-files")
	assert.NotEmpty(t, reference)
	assert.Equal(t, reference, expand(t, files, "runner=(make lint)\nrunner=(pre-commit)\n\"${runner[@]}\" run --all-files"))
}

// Each variable in a command is replaced, so two of them can both be read.
func TestPreCommitReplacesEachVariableInACommand(t *testing.T) {
	files := map[string]string{".pre-commit-config.yaml": precommitConfig}
	reference := expand(t, files, "pre-commit run --all-files")
	assert.NotEmpty(t, reference)
	assert.Equal(t, reference, expand(t, files, "runner=pre-commit\nflag=--all-files\n$runner run $flag"))
	assert.Equal(t, reference, expand(t, files, "runner=pre-commit\nflag=--all-files\n$runner run $flag $flag"), "a repeated use is replaced too")
}

// A variable with more values than maxCandidates is not expanded at all.
func TestPreCommitLeavesAVariableWithTooManyValues(t *testing.T) {
	files := map[string]string{".pre-commit-config.yaml": precommitConfig}
	script := "runner=(pre-commit)\nif [ -n \"$X\" ]; then\n  runner=(a1)\nelif [ -n \"$Y\" ]; then\n  runner=(a2)\nelif [ -n \"$Y\" ]; then\n  runner=(a3)\nelif [ -n \"$Y\" ]; then\n  runner=(a4)\nelif [ -n \"$Y\" ]; then\n  runner=(a5)\nelif [ -n \"$Y\" ]; then\n  runner=(a6)\nelif [ -n \"$Y\" ]; then\n  runner=(a7)\nelif [ -n \"$Y\" ]; then\n  runner=(a8)\nelif [ -n \"$Y\" ]; then\n  runner=(a9)\nfi\n\"${runner[@]}\" run --all-files\n"
	assert.Nil(t, expand(t, files, script), "more values than the expansion bound are not read")
}
