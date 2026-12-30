package wrapper_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustacheCase/zanadir/internal/testrepo"
	"github.com/MustacheCase/zanadir/wrapper"
	"github.com/stretchr/testify/assert"
)

func expand(t *testing.T, files map[string]string, script string) []string {
	t.Helper()
	out := wrapper.New(testrepo.Write(t, files)).Expand(script)
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func TestALongScriptExpandsInLinearTime(t *testing.T) {
	start := time.Now()
	assert.Empty(t, expand(t, nil, strings.Repeat("if trivy fs .; then echo ok; fi\n", 2000)))
	assert.Less(t, time.Since(start), 2*time.Second)
}

// Followed names the commands that Expand replaced, and only those, for the
// last Expand alone.
func TestFollowedNamesTheReplacedCommands(t *testing.T) {
	e := wrapper.New(testrepo.Write(t, scripts()))
	e.Expand("bash scripts/strict.sh\ngolangci-lint run")
	followed := e.Followed()
	assert.Len(t, followed, 1)
	assert.Equal(t, "bash scripts/strict.sh", followed[0].Command)
	assert.NotEmpty(t, followed[0].Expansion)

	e.Expand("golangci-lint run")
	assert.Empty(t, e.Followed())
}

func TestMakeFollowsTargets(t *testing.T) {
	makefile := `TOOLS := .tool
LINT ?= $(TOOLS)/golangci-lint
LINT ?= ignored
FLAGS = --timeout 5m
FLAGS += -v
VERSION != git describe

.PHONY: lint test
define HELP
	echo not a recipe
endef

lint: tidy ## run the linters
	@$(LINT) run $(FLAGS) $(shell nproc)
	-echo "$$HOME"

tidy:
	go mod tidy -diff

test: unit
check: VERBOSE = 1
ci: ; $(MAKE) lint
%.o: %.c
	cc -c $<
ifeq ($(CI),true)
unit:
	go test ./...
endif
include mk/*.mk
`
	files := map[string]string{"Makefile": makefile, "mk/extra.mk": "extra:\n\tgovulncheck ./...\n"}

	assert.Equal(t, []string{
		"go mod tidy -diff",
		".tool/golangci-lint run --timeout 5m -v",
		`echo "$HOME" || true`,
	}, expand(t, files, "make -j4 V=1 lint"))
	assert.Equal(t, []string{"go test ./..."}, expand(t, files, "make test"))
	assert.Equal(t, []string{"govulncheck ./..."}, expand(t, files, "make extra"))
	assert.Contains(t, expand(t, files, "make ci"), ".tool/golangci-lint run --timeout 5m -v")
	assert.Equal(t, []string{"go mod tidy -diff", ".tool/golangci-lint run --timeout 5m -v", `echo "$HOME" || true`},
		expand(t, files, "make"), "the first target is the default goal")
	assert.Nil(t, expand(t, files, "make check"), "a target-specific variable is not a rule")
	assert.Nil(t, expand(t, files, "make unknown"))
}

func TestMakeCatchAllHandsTheGoalOn(t *testing.T) {
	files := map[string]string{
		"Makefile": `TASK = .tool/task
.DEFAULT_GOAL := default
$(TASK):
	curl -sSfL https://example.com/install.sh | sh
%:
	@make --silent $(TASK)
	@$(TASK) $@
`,
		"Taskfile.yml": "tasks:\n  lint: ruff check .\n  default: [pytest]\n",
	}
	assert.Equal(t, []string{
		"make --silent .tool/task",
		"curl -sSfL https://example.com/install.sh | sh",
		".tool/task lint",
		"ruff check .",
	}, expand(t, files, "make lint"))
	assert.Contains(t, expand(t, files, "make"), "pytest")
}

func TestMakeFindsTheMakefile(t *testing.T) {
	files := map[string]string{
		"sub/GNUmakefile": "lint:\n\tgolangci-lint run\n",
		"ci.mk":           "lint:\n\teslint .\n",
	}
	assert.Equal(t, []string{"golangci-lint run"}, expand(t, files, "make -C sub lint"))
	assert.Equal(t, []string{"golangci-lint run"}, expand(t, files, "cd sub && make lint"))
	assert.Equal(t, []string{"eslint ."}, expand(t, files, "make -f ci.mk lint"))
	assert.Nil(t, expand(t, files, "make lint"), "no makefile in the root")
	assert.Nil(t, expand(t, files, "make -C ../elsewhere lint"))
	assert.Nil(t, expand(t, files, "cd /etc && make lint"))
}

func TestExpandInStartsFromTheDirectory(t *testing.T) {
	expander := wrapper.New(testrepo.Write(t, map[string]string{
		"Makefile":     "lint:\n\teslint .\n",
		"sub/Makefile": "lint:\n\tgolangci-lint run\n",
	}))
	assert.Equal(t, "golangci-lint run", expander.ExpandIn("sub", "make lint"))
	assert.Equal(t, "eslint .", expander.ExpandIn("", "make lint"))
	assert.Equal(t, "eslint .", expander.ExpandIn("../elsewhere", "make lint"), "outside the repository is read from the root")
	assert.Equal(t, "eslint .", expander.ExpandIn("/etc", "make lint"))
}

// Containment used to be checked on a re-joined path while the original was
// read, so a relative root or a symlink let a Makefile include escape.
func TestMakeDoesNotReadOutsideTheRepository(t *testing.T) {
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	assert.NoError(t, os.MkdirAll(filepath.Join(base, "out"), 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(base, "out", "rules.mk"), []byte("lint:\n\tgitleaks detect\n"), 0o600))
	assert.NoError(t, os.WriteFile(filepath.Join(base, "outside.mk"), []byte("lint:\n\tgitleaks detect\n"), 0o600))
	assert.NoError(t, os.MkdirAll(repo, 0o755))
	assert.NoError(t, os.Symlink("../out", filepath.Join(repo, "linked")))
	t.Chdir(base)

	for makefile, script := range map[string]string{
		"include ../outside.mk\n":   "make lint",
		"include linked/rules.mk\n": "make lint",
		"":                          "make -f linked/rules.mk lint",
	} {
		assert.NoError(t, os.WriteFile(filepath.Join(repo, "Makefile"), []byte(makefile), 0o600))
		assert.Empty(t, wrapper.New("repo").Expand(script), "%q with %q", makefile, script)
	}
}

// Each := line multiplies the value tenfold; make itself would need gigabytes.
func TestMakeBoundsExpansion(t *testing.T) {
	lines := []string{"A0 := xxxxxxxxxx"}
	for i := 1; i <= 7; i++ {
		lines = append(lines, fmt.Sprintf("A%d := %s", i, strings.TrimSpace(strings.Repeat(fmt.Sprintf("$(A%d) ", i-1), 10))))
	}
	lines = append(lines, "lint:\n\tgitleaks detect $(A7)\n")
	assert.Equal(t, []string{"gitleaks detect"}, expand(t, map[string]string{"Makefile": strings.Join(lines, "\n")}, "make lint"),
		"a value past the bound expands to nothing")
}

func TestMakeStopsOnCyclesAndSelfIncludes(t *testing.T) {
	files := map[string]string{"Makefile": "include Makefile\na: b\n\techo a\nb: a\n\techo b\n"}
	assert.Equal(t, []string{"echo b", "echo a"}, expand(t, files, "make a"))
}

func TestFollowingIsBounded(t *testing.T) {
	var chain strings.Builder
	for i := range 20 {
		fmt.Fprintf(&chain, "t%d:\n\techo %d\n\tmake t%d\n", i, i, i+1)
	}
	lines := expand(t, map[string]string{"Makefile": chain.String()}, "make t0")
	assert.NotContains(t, lines, "echo 19")
	assert.Contains(t, lines, "echo 0")

	huge := "all:\n" + strings.Repeat("\techo step\n", 3000)
	assert.Len(t, expand(t, map[string]string{"Makefile": huge}, "make"), 2000)
}

func TestTaskFollowsTasks(t *testing.T) {
	files := map[string]string{
		"Taskfile.yaml": `version: "3"
tasks:
  default:
    cmds:
      - task: static-analysis
      - cmd: go test -cover ./...
  static-analysis:
    deps: [tools, {task: generate}]
    cmd: golangci-lint run
    cmds:
      - "bouncer check ./..."
      - for: [a, b]
        cmd: echo {{.ITEM}}
      - [not, a, command]
  tools: binny install
  generate:
    - go generate ./...
  broken:
    cmd: [not, a, string]
`,
		"web/Taskfile.yml": "tasks:\n  lint: eslint .\n",
	}
	assert.Equal(t, []string{
		"binny install",
		"go generate ./...",
		"golangci-lint run",
		"bouncer check ./...",
		"echo {{.ITEM}}",
		"go test -cover ./...",
	}, expand(t, files, "task"))
	assert.Equal(t, []string{"eslint ."}, expand(t, files, "task --silent -d web lint CI=true -- --fix"))
	assert.Equal(t, []string{"eslint ."}, expand(t, files, "task --taskfile web/Taskfile.yml lint"))
	assert.Equal(t, []string{"binny install", "go generate ./..."}, expand(t, files, "task tools; task generate"))
	assert.Nil(t, expand(t, files, "task broken missing"))
	assert.Nil(t, expand(t, map[string]string{"Taskfile.yml": "tasks: [oops"}, "task lint"))
	assert.Nil(t, expand(t, map[string]string{}, "task lint"))
}

func TestToxRunsEnvironments(t *testing.T) {
	files := map[string]string{"tox.ini": `# comment
[tox]
envlist = py313, lint

[testenv]
deps = pytest
commands =
    uv sync
    pytest --cov src {posargs}

[testenv:lint]
commands = - ruff check .
not a key
`}
	assert.Equal(t, []string{"uv sync", "pytest --cov src {posargs}"}, expand(t, files, `uv run --frozen tox -e "$TOXENV"`))
	assert.Equal(t, []string{"ruff check . || true"}, expand(t, files, "python -m tox -e lint,lint -- -x && tox -e lint"))
	assert.Equal(t, []string{"uv sync", "pytest --cov src {posargs}", "ruff check . || true"}, expand(t, files, "tox"))
	assert.Equal(t, []string{"uv sync", "pytest --cov src {posargs}"},
		expand(t, map[string]string{"tox.ini": "[testenv]\ncommands =\n    uv sync\n    pytest --cov src {posargs}\n"}, "poetry run tox"))
	assert.Nil(t, expand(t, map[string]string{}, "tox"))
}

func TestNothingToFollow(t *testing.T) {
	assert.Nil(t, expand(t, map[string]string{"Makefile": "lint:\n\techo\n"}, "golangci-lint run\n\nsudo FOO=1"))
}

// A wrapper's own way of ignoring a failure is kept as "|| true", which
// grading reads as it reads the shell's.
func TestWrappersKeepTheirIgnoreMarkers(t *testing.T) {
	makefile := map[string]string{"Makefile": "lint:\n\t-golangci-lint run\n\tgo vet ./...\nall:\n\t-$(MAKE) lint\ntest:\n\tgo test ./...\n"}
	assert.Equal(t, []string{"golangci-lint run || true", "go vet ./..."}, expand(t, makefile, "make lint"))
	assert.Equal(t, []string{"make lint || true", "golangci-lint run || true", "go vet ./... || true"}, expand(t, makefile, "make all"), "ignoring reaches through a nested make")
	for _, flags := range []string{"-i", "-ik", "--ignore-errors"} {
		assert.Equal(t, []string{"go test ./... || true"}, expand(t, makefile, "make "+flags+" test"), flags)
	}
	assert.Equal(t, []string{"go test ./..."}, expand(t, makefile, "make -k test"), "-k keeps going but still fails")

	ignoring := map[string]string{"Makefile": ".IGNORE: lint\nlint:\n\tgolangci-lint run\ntest:\n\tgo test ./...\n"}
	assert.Equal(t, []string{"golangci-lint run || true"}, expand(t, ignoring, "make lint"))
	assert.Equal(t, []string{"go test ./..."}, expand(t, ignoring, "make test"))
	assert.Equal(t, []string{"go test ./... || true"}, expand(t, map[string]string{"Makefile": ".IGNORE:\ntest:\n\tgo test ./...\n"}, "make test"))

	tox := map[string]string{"tox.ini": "[testenv]\nignore_outcome = True\ncommands = pytest\n[testenv:lint]\nignore_errors = true\ncommands = ruff check .\n"}
	assert.Equal(t, []string{"pytest || true"}, expand(t, tox, "tox -e py"))
	assert.Equal(t, []string{"ruff check . || true"}, expand(t, tox, "tox -e lint"), "an env inherits [testenv]'s ignore_outcome")
	assert.Equal(t, []string{"ruff check ."}, expand(t, map[string]string{"tox.ini": "[testenv:lint]\nignore_errors = true\ncommands = ruff check .\n"}, "tox -e lint"),
		"ignore_errors still fails the environment")

	task := map[string]string{"Taskfile.yml": "tasks:\n  secrets:\n    cmds:\n      - cmd: gitleaks detect\n        ignore_error: true\n      - trufflehog git .\n  all:\n    ignore_error: true\n    cmds: [semgrep scan, {task: secrets}]\n"}
	assert.Equal(t, []string{"gitleaks detect || true", "trufflehog git ."}, expand(t, task, "task secrets"))
	assert.Equal(t, []string{"semgrep scan || true", "gitleaks detect || true", "trufflehog git . || true"}, expand(t, task, "task all"))
}

func TestTaskFollowsIncludes(t *testing.T) {
	files := map[string]string{
		"Taskfile.yml": `version: '3'
includes:
  sec: ./taskfiles/security.yml
  lint:
    taskfile: ./lint
    dir: ./src
  common:
    taskfile: ./taskfiles/common.yml
    flatten: true
  outside: ../outside.yml
tasks:
  ci:
    deps: [sec:leaks, lint:go, fmt]
`,
		"taskfiles/security.yml": "version: '3'\nincludes:\n  deep: ./deep.yml\ntasks:\n  leaks:\n    cmds:\n      - gitleaks detect\n      - task: deep:sast\n",
		"taskfiles/deep.yml":     "version: '3'\ntasks:\n  sast: semgrep ci\n",
		"lint/Taskfile.yml":      "version: '3'\ntasks:\n  go: golangci-lint run\n",
		"taskfiles/common.yml":   "version: '3'\ntasks:\n  fmt: gofmt -l .\n",
		"src/main.go":            "package main\n",
	}
	assert.Equal(t, []string{"gitleaks detect", "semgrep ci", "golangci-lint run", "gofmt -l ."}, expand(t, files, "task ci"),
		"a namespace, a nested one, a directory include and a flattened include")
	assert.Equal(t, []string{"semgrep ci"}, expand(t, files, "task sec:deep:sast"))
	assert.Nil(t, expand(t, files, "task outside:anything"), "an include outside the repository is not read")
	assert.Nil(t, expand(t, files, "task sec:missing"))
}

func TestToxSubstitutesReferences(t *testing.T) {
	files := map[string]string{"tox.ini": `[tox]
envlist = py, lint

[base]
commands =
    pytest -q
    coverage xml

[testenv]
commands = {[base]commands}

[testenv:lint]
commands =
    {[testenv:style]commands}
    {[nowhere]commands}

[testenv:style]
commands = ruff check .
`}
	assert.Equal(t, []string{"pytest -q", "coverage xml", "ruff check .", "{[nowhere]commands}"}, expand(t, files, "tox"),
		"a reference the file does not define is left as written")
}

// A file that includes or refers to itself stops at the depth bound.
func TestIncludesAndReferencesThatLoopStop(t *testing.T) {
	loop := map[string]string{"Taskfile.yml": "version: '3'\nincludes:\n  me: ./Taskfile.yml\ntasks:\n  x: gitleaks detect\n"}
	assert.Equal(t, []string{"gitleaks detect"}, expand(t, loop, "task me:me:x"))
	assert.Nil(t, expand(t, loop, "task "+strings.Repeat("me:", 20)+"x"))

	twice := map[string]string{"Taskfile.yml": "version: '3'\ntasks:\n  ci:\n    deps: [lint, lint]\n  lint: golangci-lint run\n"}
	assert.Equal(t, []string{"golangci-lint run"}, expand(t, twice, "task ci"), "a task is followed once")

	tox := map[string]string{"tox.ini": "[tox]\nenvlist = py\n[testenv]\ncommands = {[testenv]commands}\n"}
	assert.Len(t, expand(t, tox, "tox"), 1)
}

// A caller that discards a build tool's failure discards what it runs.
func TestASwallowedCallSwallowsWhatItExpands(t *testing.T) {
	files := map[string]string{
		"Makefile":     "lint:\n\tgolangci-lint run\n",
		"package.json": `{"scripts": {"lint": "eslint ."}}`,
	}
	assert.Equal(t, []string{"golangci-lint run || true"}, expand(t, files, "make lint || true"))
	assert.Equal(t, []string{"eslint . || true"}, expand(t, files, "npm run lint || echo 'lint failed'"))
	assert.Equal(t, []string{"golangci-lint run || true"}, expand(t, files, "if make lint; then echo ok; fi"))
	assert.Equal(t, []string{"golangci-lint run"}, expand(t, files, "make lint || exit 1"), "a re-raise still fails")
	assert.Equal(t, []string{"golangci-lint run"}, expand(t, files, "make lint\nmake lint || true"), "one call that can fail is enough")
	assert.Equal(t, []string{"golangci-lint run || true", "eslint ."}, expand(t, files, "make lint || true && npm run lint"), "only the swallowed call")
}

func TestWrappedBuildToolsAreFollowed(t *testing.T) {
	files := map[string]string{"Makefile": "lint:\n\tgolangci-lint run\n"}
	for run, want := range map[string]string{
		"timeout 10m make lint":       "golangci-lint run",
		"sudo -E nice -n 5 make lint": "golangci-lint run",
		"env CI=1 make lint":          "golangci-lint run",
		// A condition handles the failure, wrapped or not.
		"if make lint":             "golangci-lint run || true",
		"if timeout 10m make lint": "golangci-lint run || true",
		"! timeout 10m make lint":  "golangci-lint run || true",
	} {
		assert.Equal(t, []string{want}, expand(t, files, run), run)
	}
	assert.Nil(t, expand(t, files, "command -v make"), "command -v runs nothing")
	assert.Nil(t, expand(t, files, "timeout --frobnicate 5 make lint"), "an unknown option is not guessed")
}

func TestTaskExpandsStaticVars(t *testing.T) {
	files := map[string]string{"Taskfile.yml": `version: '3'
vars:
  TOOL_DIR: .tool
  GOLANGCI_LINT: '{{ .TOOL_DIR }}/golangci-lint'
  BOUNCER: '{{ .TOOL_DIR }}/bouncer'
  DYNAMIC: {sh: 'echo do-not-run'}
  LOOP: '{{ .LOOP }}'
tasks:
  lint:
    cmds: ['{{ .GOLANGCI_LINT }} run --tests=false']
  licenses: '{{.BOUNCER}} check ./...'
  override:
    vars: {TOOL_DIR: bin}
    cmd: '{{ .GOLANGCI_LINT }} run'
  unknown: 'echo x{{ .DYNAMIC }}{{ .MISSING }}y'
  cycle: 'echo {{ .LOOP }}'
  template: 'echo {{ .TOOL_DIR | quote }}'
  loop:
    cmds:
      - for: [a, b]
        cmd: 'golangci-lint run {{.ITEM}}'
`}
	assert.Equal(t, []string{".tool/golangci-lint run --tests=false"}, expand(t, files, "task lint"))
	assert.Equal(t, []string{".tool/bouncer check ./..."}, expand(t, files, "task licenses"))
	assert.Equal(t, []string{"bin/golangci-lint run"}, expand(t, files, "task override"))
	assert.Equal(t, []string{"echo xy"}, expand(t, files, "task unknown"))
	assert.Equal(t, []string{"echo {{ .LOOP }}"}, expand(t, files, "task cycle"))
	assert.Equal(t, []string{"echo {{ .TOOL_DIR | quote }}"}, expand(t, files, "task template"))
	assert.Equal(t, []string{"golangci-lint run {{.ITEM}}"}, expand(t, files, "task loop"))
}

func TestTaskExpandsTaskOnlyVars(t *testing.T) {
	files := map[string]string{"Taskfile.yml": `version: '3'
tasks:
  lint:
    vars: {TOOL_DIR: bin}
    cmd: '{{ .TOOL_DIR }}/golangci-lint run'
`}
	assert.Equal(t, []string{"bin/golangci-lint run"}, expand(t, files, "task lint"))
}

func TestTaskRejectsOversizedExpansion(t *testing.T) {
	// maxExpanded is 1 MiB; the command plus this variable exceeds the bound.
	files := map[string]string{"Taskfile.yml": fmt.Sprintf(`version: '3'
vars:
  LARGE: '%s'
tasks:
  lint: 'echo {{ .LARGE }}'
`, strings.Repeat("x", 1<<20))}
	assert.Nil(t, expand(t, files, "task lint"))
}
