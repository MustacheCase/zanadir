package shell_test

import (
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/internal/shell"
	"github.com/stretchr/testify/assert"
)

func TestBareExitReraises(t *testing.T) {
	runs := func(command string) bool { return strings.Contains(command, "govulncheck") }
	for script, swallowed := range map[string]bool{
		"govulncheck ./... || exit":                       false,
		"govulncheck ./... || return":                     false,
		"govulncheck ./... || { exit; }":                  false,
		"govulncheck ./... || (\n  return\n)":             false,
		"govulncheck ./... || { echo vulnerable; exit; }": true,
		"govulncheck ./... || {\n  echo vulnerable\n  return\n}": true,
		"if ! govulncheck ./...; then exit; fi":           true,
		"govulncheck ./... || exit 0":                     true,
		"govulncheck ./... || return 0":                   true,
		"govulncheck ./... || echo \"failed || exit\"":    true,
		"govulncheck ./... || true # failed || exit":      true,
		"govulncheck ./... ||\nexit":                      false,
		"govulncheck ./... || exit # fail the build":     false,
		"govulncheck ./... || exit &":                     true,
		"govulncheck ./... || exit; echo done":            true,
		"govulncheck ./... || exit 1":                     false,
		"govulncheck ./... || return 1":                   false,
	} {
		t.Run(script, func(t *testing.T) {
			assert.Equal(t, swallowed, shell.Swallowed(script, runs))
		})
	}
}
