package app

import (
	"os"
	"testing"
)

// zanadir's own CI sets GITHUB_STEP_SUMMARY; these scans stay out of it.
func TestMain(m *testing.M) {
	_ = os.Unsetenv("GITHUB_STEP_SUMMARY")
	os.Exit(m.Run())
}
