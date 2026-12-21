package wrapper

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGlobDirsWalksFromAStarOnlyPattern(t *testing.T) {
	assert.NotPanics(t, func() { globDirs("**") })
	assert.NotPanics(t, func() { globDirs("packages/**/nested") })
	assert.False(t, globMatchParts([]string{"pkg"}, nil))
	assert.True(t, globMatch("packages/**", filepath.Join("packages", "web")))
}
