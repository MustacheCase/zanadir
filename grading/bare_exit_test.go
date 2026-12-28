package grading

import (
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/parser"
	"github.com/stretchr/testify/assert"
)

// A bare exit or return directly after || keeps the failing tool's status (#973).
func TestBareExitAfterOrPreservesFailure(t *testing.T) {
	for run, expected := range map[string]Verdict{
		"govulncheck ./... || exit":                                Enforcing,
		"govulncheck ./... || return":                              Enforcing,
		"govulncheck ./... || exit $?":                             Enforcing,
		"govulncheck ./... ||exit":                                 Enforcing,
		"govulncheck ./... || exit; echo done":                     Enforcing,
		"govulncheck ./... || exit # fail the build":               Enforcing,
		"govulncheck ./... || { exit; }":                           Enforcing,
		"govulncheck ./... || (exit)":                              Enforcing,
		"govulncheck ./... || {\n  exit\n}":                        Enforcing,
		"govulncheck ./... ||\n  exit":                             Enforcing,
		"scan() { govulncheck ./... || return; }\nscan":            Enforcing,
		"scan() { govulncheck ./... || { return; }; }\nscan":       Enforcing,
		"govulncheck ./... || { echo \"vulnerable\"; exit; }":      Advisory,
		"govulncheck ./... || {\n  echo \"vulnerable\"\n  exit\n}": Advisory,
		"if ! govulncheck ./...; then exit; fi":                    Advisory,
		"if ! govulncheck ./...; then return; fi":                  Advisory,
		"govulncheck ./... || exit 0":                              Advisory,
		"govulncheck ./... || return 0":                            Advisory,
		"govulncheck ./... || echo exit":                           Advisory,
		"govulncheck ./... || echo 'failed || exit'":               Advisory,
		"govulncheck ./... || true # || exit":                      Advisory,
		"govulncheck ./... || exit-handler":                        Advisory,
	} {
		t.Run(run, func(t *testing.T) {
			verdicts := gradeFile(t, parser.NewGithubParser(), ".github/workflows/ci.yml", `
on: pull_request
jobs:
  ci:
    steps:
      - run: |
          `+strings.ReplaceAll(run, "\n", "\n          ")+`
`)
			assert.Equal(t, expected, verdicts["SCA"])
		})
	}
}
