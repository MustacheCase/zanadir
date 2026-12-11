package testrepo

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommittedHoldsTheFilesInACommit(t *testing.T) {
	dir := Committed(t, map[string]string{"a/b.txt": "x"})
	assert.DirExists(t, filepath.Join(dir, ".git"))
	out, err := exec.Command("git", "-C", dir, "ls-files").Output()
	require.NoError(t, err)
	assert.Equal(t, "a/b.txt\n", string(out))
	data, err := os.ReadFile(filepath.Join(dir, "a", "b.txt"))
	require.NoError(t, err)
	assert.Equal(t, "x", string(data))
}
