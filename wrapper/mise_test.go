package wrapper_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func miseRepo() map[string]string {
	return map[string]string{
		"mise.toml": `[tools]
go = "1.26"

[tasks.lint]
description = "lint [all] {the} code"
run = "golangci-lint run"
alias = "l"

[tasks.vulncheck]
run = '''
govulncheck ./...
'''

[tasks."lint:actions"]
run = ["actionlint", "zizmor ."]

[tasks.build]
run = "go build ./..."

[tasks.test]
depends = ["build --release"]
run = "go test ./..."
depends_post = "report"

[tasks.report]
run = "echo done"

[tasks.ci]
run = [{ task = "lint" }, { tasks = ["test", "missing"] }, "echo ci"]

[tasks.loop]
depends = ["loop"]
run = "echo loop"

[tasks.web]
dir = "web"
run = "eslint ."

[tasks.script]
file = "scripts/check.sh"

[tasks.default]
run = "echo default"

[tasks]
fmt = "gofmt -l ."
check = ["go vet ./...", "staticcheck ./..."]
`,
		"scripts/check.sh": "#!/bin/sh\nshellcheck scripts/*.sh\n",
	}
}

func TestMiseFollowsTasks(t *testing.T) {
	files := miseRepo()
	for script, want := range map[string][]string{
		"mise run lint":                      {"golangci-lint run"},
		"mise r vulncheck":                   {"govulncheck ./..."},
		"mise run lint:actions":              {"actionlint", "zizmor ."},
		"mise run l":                         {"golangci-lint run"},
		"mise run test":                      {"go build ./...", "go test ./...", "echo done"},
		"mise run ci":                        {"golangci-lint run", "go build ./...", "go test ./...", "echo done", "echo ci"},
		"mise run loop":                      {"echo loop"},
		"mise run":                           {"echo default"},
		"mise tasks run build":               {"go build ./..."},
		"mise run --jobs 4 lint --fix":       {"golangci-lint run"},
		"mise run lint ::: vulncheck":        {"golangci-lint run", "govulncheck ./..."},
		"mise run 'lint*'":                   {"golangci-lint run", "actionlint", "zizmor ."},
		"mise run script":                    {"scripts/check.sh", "shellcheck scripts/*.sh"},
		"mise run --dry-run lint":            nil,
		"mise run missing":                   nil,
		"mise install && mise run vulncheck": {"govulncheck ./..."},
		"mise run fmt; mise run check":       {"gofmt -l .", "go vet ./...", "staticcheck ./..."},
	} {
		assert.Equal(t, want, expand(t, files, script), script)
	}
}

func TestMiseReadsEveryConfigLocation(t *testing.T) {
	for _, name := range []string{"mise.toml", ".mise.toml", "mise/config.toml", ".mise/config.toml", ".config/mise.toml", ".config/mise/config.toml"} {
		files := map[string]string{name: "[tasks.lint]\nrun = \"golangci-lint run\"\n"}
		assert.Equal(t, []string{"golangci-lint run"}, expand(t, files, "mise run lint"), name)
	}
	files := map[string]string{
		"mise.toml":         "[tasks.lint]\nrun = \"golangci-lint run\"\n[tasks.test]\nrun = \"go test ./...\"\n",
		".config/mise.toml": "[tasks.lint]\nrun = \"echo shadowed\"\n",
		"sub/mise.toml":     "[tasks.test]\nrun = \"pytest\"\n",
	}
	assert.Equal(t, []string{"golangci-lint run"}, expand(t, files, "mise run lint"))
	assert.Equal(t, []string{"pytest", "golangci-lint run"}, expand(t, files, "cd sub && mise run test ::: lint"))
	assert.Equal(t, []string{"pytest"}, expand(t, files, "mise run -C sub test"))
}

func TestMiseIgnoresWhatItCannotRead(t *testing.T) {
	assert.Nil(t, expand(t, map[string]string{}, "mise run lint"))
	assert.Nil(t, expand(t, map[string]string{"mise.toml": "[tasks.lint\nrun = "}, "mise run lint"))
	assert.Nil(t, expand(t, map[string]string{"mise.toml": "[tasks]\nlint = 3\n"}, "mise run lint"))
	assert.Nil(t, expand(t, map[string]string{"mise.toml": "[tasks.lint]\nrun = \"eslint .\"\n"}, "mise exec -- lint"))

	start := time.Now()
	deep := "[tasks.lint]\nrun = \"golangci-lint run\"\nx = " + strings.Repeat("{a=", 1<<16) + "\n"
	assert.Nil(t, expand(t, map[string]string{"mise.toml": deep}, "mise run lint"))
	shallow := "[tasks.lint]\nrun = \"golangci-lint run\"\nx = \"\\\"" + strings.Repeat("[{", 1<<12) + "\"\ny = '''[[['''\n# [[[[\n"
	assert.Equal(t, []string{"golangci-lint run"}, expand(t, map[string]string{"mise.toml": shallow}, "mise run lint"))
	assert.Less(t, time.Since(start), 2*time.Second)
}
