package remote

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/internal/testrepo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSnapshotWritesWhatAScanReadsAtTheCommit(t *testing.T) {
	big := `{"resources": "` + strings.Repeat("x", headBytes) + `"}`
	dir := testrepo.Committed(t, map[string]string{
		".github/workflows/ci.yml": "on: pull_request\n",
		"main.go":                  "package main\n",
		"infra/stack.json":         big,
		"node_modules/a/x.json":    "{}",
	})
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".github/workflows/ci.yml"), []byte("on: push\n"), 0o600))

	snap, cleanup, err := Snapshot(context.Background(), dir, "HEAD")
	require.NoError(t, err)
	defer cleanup()

	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(snap, name))
		require.NoError(t, err, name)
		return string(data)
	}
	assert.Equal(t, "on: pull_request\n", read(".github/workflows/ci.yml"), "the committed version, not the working tree's")
	assert.Empty(t, read("main.go"), "a file a scan reads by name only is a placeholder")
	assert.Len(t, read("infra/stack.json"), headBytes, "JSON keeps its head")
	assert.Empty(t, read("node_modules/a/x.json"))
	assert.DirExists(t, filepath.Join(snap, ".git"))

	cleanup()
	assert.NoDirExists(t, snap)
}

func TestSnapshotSkipsLinksAndFailsWithoutACommit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir := testrepo.Committed(t, map[string]string{"ci.yml": "x"})
	require.NoError(t, os.Symlink("ci.yml", filepath.Join(dir, "link.yml")))
	git := func(args ...string) {
		_, err := gitOutput(dir, args...)
		require.NoError(t, err)
	}
	git("add", "link.yml")
	git("-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "link")
	snap, cleanup, err := Snapshot(context.Background(), dir, "HEAD")
	require.NoError(t, err)
	defer cleanup()
	assert.NoFileExists(t, filepath.Join(snap, "link.yml"))

	_, _, err = Snapshot(context.Background(), dir, "no-such-revision")
	assert.ErrorContains(t, err, "git ls-tree")
}

func gitOutput(dir string, args ...string) ([]byte, error) {
	return git(context.Background(), dir, nil, args...)
}

func TestCopyBlobRejectsWhatIsNotABlob(t *testing.T) {
	target := filepath.Join(t.TempDir(), "f")
	for _, header := range []string{"", "abc missing\n", "abc blob x\n"} {
		assert.Error(t, copyBlob(bufio.NewReader(strings.NewReader(header)), blob{"abc", target, 1}), header)
	}
}

func TestWriteSnapshotStopsAtTheLimits(t *testing.T) {
	old := maxFiles
	t.Cleanup(func() { maxFiles = old })
	maxFiles = 1
	listing := "100644 blob a 1\ta.txt\x00100644 blob b 1\tb.txt\x00"
	assert.ErrorContains(t, writeSnapshot(context.Background(), ".", t.TempDir(), []byte(listing)), "more than 1 files")

	maxFiles = old
	assert.ErrorContains(t, writeSnapshot(context.Background(), ".", t.TempDir(), []byte("100644 blob a 1\t../x.yml\x00")), "outside")

	oldKept := maxKeptBytes
	t.Cleanup(func() { maxKeptBytes = oldKept })
	maxKeptBytes = 1
	assert.ErrorContains(t, writeSnapshot(context.Background(), ".", t.TempDir(), []byte("100644 blob a 2\tci.yml\x00")), "exceed")
}

// Past the size limits a file is a placeholder, as in a fetch.
func TestWriteSnapshotLeavesOversizedFilesEmpty(t *testing.T) {
	out := t.TempDir()
	listing := "100644 blob a 999999999999\tci.yml\x00100644 blob b 5\tnode_modules/x.json\x00100644 blob c 1\t.git/config\x00"
	require.NoError(t, writeSnapshot(context.Background(), ".", out, []byte(listing)))
	for _, name := range []string{"ci.yml", "node_modules/x.json"} {
		info, err := os.Stat(filepath.Join(out, name))
		require.NoError(t, err)
		assert.Zero(t, info.Size(), name)
	}
	assert.NoFileExists(t, filepath.Join(out, ".git", "config"), "nothing is written into the marker")
	assert.Error(t, writeSnapshot(context.Background(), ".", out, nil), "the .git marker exists already")
	assert.Error(t, writeSnapshot(context.Background(), ".", t.TempDir(), []byte("100644 blob a 1\tx\x00100644 blob b 1\tx/y\x00")), "a file where a directory must go")
}

func TestReadBlobsStopsOnAMissingObjectOrGit(t *testing.T) {
	dir := testrepo.Committed(t, map[string]string{"ci.yml": "x"})
	target := filepath.Join(t.TempDir(), "ci.yml")
	assert.Error(t, readBlobs(context.Background(), dir, []blob{{strings.Repeat("0", 40), target, 1}}))

	t.Setenv("PATH", "")
	assert.Error(t, readBlobs(context.Background(), dir, []blob{{"a", target, 1}}))
}

func TestCopyBlobFailsWhenItCannotWrite(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	r := bufio.NewReader(strings.NewReader("abc blob 1\nx\n"))
	assert.Error(t, copyBlob(r, blob{"abc", filepath.Join(file, "sub"), 1}))
}

func TestReadsFileFollowsWhatAFetchKeeps(t *testing.T) {
	assert.True(t, ReadsFile(".github/workflows/ci.yml"))
	assert.True(t, ReadsFile("Makefile"))
	assert.False(t, ReadsFile("main.go"))
}
