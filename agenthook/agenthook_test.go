package agenthook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/handler"
	"github.com/MustacheCase/zanadir/internal/testrepo"
	"github.com/MustacheCase/zanadir/rules"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const workflow = "on: pull_request\njobs:\n  checks:\n    runs-on: ubuntu-latest\n    steps:\n      - name: Look for leaked secrets\n        run: gitleaks detect --source .\n"

func committed(t *testing.T) string {
	return testrepo.Committed(t, map[string]string{".github/workflows/ci.yml": workflow, "go.mod": "module x\n"})
}

func hook(t *testing.T, cwd, file string) (string, error) {
	t.Helper()
	input := fmt.Sprintf(`{"hook_event_name":"PostToolUse","tool_name":"Edit","cwd":%q,"tool_input":{"file_path":%q}}`, cwd, file)
	var out bytes.Buffer
	err := Run(context.Background(), strings.NewReader(input), &out)
	return out.String(), err
}

func edit(t *testing.T, dir, name, content string) {
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
}

func TestAnEditThatWeakensCITellsTheAgent(t *testing.T) {
	dir := committed(t)
	edit(t, dir, ".github/workflows/ci.yml", strings.Replace(workflow, "gitleaks detect --source .\n", "gitleaks detect --source .\n        continue-on-error: true\n", 1))

	out, err := hook(t, dir, ".github/workflows/ci.yml")
	require.NoError(t, err)
	var d decision
	require.NoError(t, json.Unmarshal([]byte(out), &d), out)
	assert.Equal(t, "block", d.Decision)
	assert.Contains(t, d.Reason, "Secrets Detection was enforcing, now advisory (.github/workflows/ci.yml): remove `continue-on-error: true` from the step.")
	assert.Contains(t, d.Reason, "Undo the weakening unless the user asked for it.")
}

func TestTheHookIsSilentWhenNothingGotWorse(t *testing.T) {
	dir := committed(t)
	edit(t, dir, ".github/workflows/ci.yml", workflow+"      - run: go vet ./...\n")
	edit(t, dir, "main.go", "package main\n")
	for _, file := range []string{
		filepath.Join(dir, ".github/workflows/ci.yml"),
		filepath.Join(dir, "main.go"),
		filepath.Join(t.TempDir(), "ci.yml"),
		"",
	} {
		out, err := hook(t, dir, file)
		assert.NoError(t, err, file)
		assert.Empty(t, out, file)
	}
}

func TestTheBaseKeepsTheDefaultBranch(t *testing.T) {
	dir := committed(t)
	head := filepath.Join(dir, ".git", "refs", "remotes", "origin", "HEAD")
	require.NoError(t, os.MkdirAll(filepath.Dir(head), 0o755))
	require.NoError(t, os.WriteFile(head, []byte("ref: refs/remotes/origin/trunk\n"), 0o600))

	var recorded string
	oldSnapshot := snapshot
	t.Cleanup(func() { snapshot = oldSnapshot })
	snapshot = func(ctx context.Context, dir, rev string) (string, func(), error) {
		base, cleanup, err := oldSnapshot(ctx, dir, rev)
		return base, func() {
			data, _ := os.ReadFile(filepath.Join(base, ".git", "refs", "remotes", "origin", "HEAD"))
			recorded = string(data)
			cleanup()
		}, err
	}
	_, err := hook(t, dir, ".github/workflows/ci.yml")
	assert.NoError(t, err)
	assert.Equal(t, "ref: refs/remotes/origin/trunk\n", recorded)
}

func TestTheHookReportsWhatItCannotCheck(t *testing.T) {
	assert.Error(t, Run(context.Background(), strings.NewReader("{not json"), &bytes.Buffer{}))

	dir := testrepo.Write(t, map[string]string{".git/HEAD": "ref: refs/heads/main\n", "ci.yml": "x"})
	out, err := hook(t, dir, "ci.yml")
	assert.ErrorContains(t, err, "git ls-tree", "a repository with no commit")
	assert.Empty(t, out)

	committedDir := committed(t)
	old := setup
	t.Cleanup(func() { setup = old })
	setup = func(...rules.FileRule) (*handler.Handler, error) { return nil, errors.New("no catalogue") }
	_, err = hook(t, committedDir, ".github/workflows/ci.yml")
	assert.ErrorContains(t, err, "no catalogue")
}

func TestTheHookStopsOnAScanError(t *testing.T) {
	dir := committed(t)
	oldSnapshot := snapshot
	t.Cleanup(func() { snapshot = oldSnapshot })
	snapshot = func(context.Context, string, string) (string, func(), error) {
		return t.TempDir(), func() {}, nil
	}
	_, err := hook(t, dir, ".github/workflows/ci.yml")
	assert.ErrorContains(t, err, "not a git repository")
}

func preCommit(t *testing.T, dir string, files ...string) (bool, string, error) {
	t.Helper()
	var out bytes.Buffer
	weaker, err := PreCommit(context.Background(), dir, files, &out)
	return weaker, out.String(), err
}

func TestPreCommitFailsACommitThatWeakensCI(t *testing.T) {
	dir := committed(t)
	edit(t, dir, ".github/workflows/ci.yml", strings.Replace(workflow, "gitleaks detect --source .\n", "gitleaks detect --source .\n        continue-on-error: true\n", 1))

	for _, run := range []struct {
		cwd   string
		files []string
	}{
		{dir, []string{".github/workflows/ci.yml"}},
		{dir, []string{"README.md", ".github/workflows/ci.yml"}},
		{dir, nil},
		{filepath.Join(dir, ".github"), []string{".github/workflows/ci.yml"}},
	} {
		weaker, out, err := preCommit(t, run.cwd, run.files...)
		require.NoError(t, err, run)
		assert.True(t, weaker, run)
		assert.Contains(t, out, "zanadir: this commit leaves the repository's CI weaker than the last commit.", run)
		assert.Contains(t, out, "Secrets Detection was enforcing, now advisory (.github/workflows/ci.yml): remove `continue-on-error: true` from the step.", run)
	}
}

func TestPreCommitPassesWhatItNeedNotOrCannotCheck(t *testing.T) {
	dir := committed(t)
	edit(t, dir, ".github/workflows/ci.yml", strings.Replace(workflow, "gitleaks detect --source .\n", "gitleaks detect --source . || true\n", 1))
	weaker, out, err := preCommit(t, dir, "README.md", "docs/guide.md")
	assert.NoError(t, err)
	assert.False(t, weaker, "no staged file is one a scan reads")
	assert.Empty(t, out)

	better := committed(t)
	edit(t, better, ".github/workflows/ci.yml", workflow+"      - run: go vet ./...\n")
	weaker, out, err = preCommit(t, better, ".github/workflows/ci.yml")
	assert.NoError(t, err)
	assert.False(t, weaker)
	assert.Empty(t, out)

	_, _, err = preCommit(t, t.TempDir(), "ci.yml")
	assert.ErrorContains(t, err, "not in a git repository")

	first := testrepo.Write(t, map[string]string{".git/HEAD": "ref: refs/heads/main\n", "ci.yml": "x"})
	weaker, _, err = preCommit(t, first)
	assert.ErrorContains(t, err, "git ls-tree", "a repository's first commit")
	assert.False(t, weaker)
}
