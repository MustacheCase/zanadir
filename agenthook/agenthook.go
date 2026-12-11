// Package agenthook checks a coding agent's edit as a Claude Code PostToolUse
// hook: when the edited file is one a scan reads, it compares the working tree
// with the last commit and tells the agent only what the change made worse.
package agenthook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustacheCase/zanadir/config"
	"github.com/MustacheCase/zanadir/gate"
	"github.com/MustacheCase/zanadir/handler"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/remote"
)

// setup and snapshot are replaced in tests.
var (
	setup    = handler.Setup
	snapshot = remote.Snapshot
)

type payload struct {
	Cwd       string `json:"cwd"`
	ToolInput struct {
		FilePath string `json:"file_path"`
	} `json:"tool_input"`
}

type decision struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

// Run reads the hook's input from in and writes a block decision to out when
// the edit weakens CI. It is silent otherwise, and on anything it cannot
// check: a hook must never stand in the agent's way for zanadir's sake.
func Run(ctx context.Context, in io.Reader, out io.Writer) error {
	var p payload
	if err := json.NewDecoder(io.LimitReader(in, 1<<20)).Decode(&p); err != nil {
		return err
	}
	root, file, ok := locate(p.Cwd, p.ToolInput.FilePath)
	if !ok || !remote.ReadsFile(file) {
		return nil
	}
	report, err := regressions(ctx, root)
	if err != nil || report == "" {
		return err
	}
	return json.NewEncoder(out).Encode(decision{Decision: "block", Reason: reason(report)})
}

// locate finds the checkout holding the edited file, and the file's path in it.
func locate(cwd, path string) (string, string, bool) {
	if path == "" {
		return "", "", false
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			rel, err := filepath.Rel(dir, path)
			return dir, filepath.ToSlash(rel), err == nil
		}
		if dir == filepath.Dir(dir) {
			return "", "", false
		}
	}
}

func regressions(ctx context.Context, root string) (string, error) {
	base, cleanup, err := snapshot(ctx, root, "HEAD")
	if err != nil {
		return "", err
	}
	defer cleanup()
	if branch := gate.DefaultBranch(root); branch != "" {
		head := filepath.Join(base, ".git", "refs", "remotes", "origin", "HEAD")
		if err := os.MkdirAll(filepath.Dir(head), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(head, []byte("ref: refs/remotes/origin/"+branch+"\n"), 0o600); err != nil {
			return "", err
		}
	}
	h, err := setup()
	if err != nil {
		return "", err
	}
	var text bytes.Buffer
	cfg := &config.Config{Dir: root, CompareDir: base, Compare: "HEAD", Output: config.OutputTable, Out: &text}
	if err := h.Execute(cfg); err != nil {
		var enforce *models.EnforceError
		if !errors.As(err, &enforce) {
			return "", err
		}
		return text.String(), nil
	}
	return "", nil
}

func reason(report string) string {
	return "zanadir: this edit leaves the repository's CI weaker than the last commit.\n" +
		strings.TrimSpace(report) + "\n" +
		"Undo the weakening unless the user asked for it. If they did, tell them what it stops the CI from catching."
}
