package remote

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Snapshot writes the files a scan reads, as they are at rev in the local
// checkout dir, to a new temporary directory, which the returned function
// removes. Like Fetch, every other file is an empty placeholder. It only reads
// git objects (ls-tree and cat-file), so no filter, hook or index setting in
// the checkout runs.
func Snapshot(ctx context.Context, dir, rev string) (string, func(), error) {
	listing, err := git(ctx, dir, nil, "ls-tree", "-r", "-z", "-l", "--full-tree", rev)
	if err != nil {
		return "", nil, err
	}
	out, err := os.MkdirTemp("", "zanadir-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(out) }
	if err := writeSnapshot(ctx, dir, out, listing); err != nil {
		cleanup()
		return "", nil, err
	}
	return out, cleanup, nil
}

type blob struct {
	object, target string
	size           int64
}

func writeSnapshot(ctx context.Context, dir, out string, listing []byte) error {
	if err := os.Mkdir(filepath.Join(out, ".git"), 0o755); err != nil {
		return err
	}
	var blobs []blob
	files, kept, heads := 0, int64(0), int64(0)
	for _, line := range bytes.Split(listing, []byte{0}) {
		meta, path, found := strings.Cut(string(line), "\t")
		fields := strings.Fields(meta)
		if !found || len(fields) != 4 || fields[1] != "blob" || fields[0] == "120000" {
			continue
		}
		if first, _, _ := strings.Cut(path, "/"); strings.EqualFold(first, ".git") {
			continue
		}
		target, err := within(out, path)
		if err != nil {
			return err
		}
		if files++; files > maxFiles {
			return fmt.Errorf("more than %d files", maxFiles)
		}
		size, _ := strconv.ParseInt(fields[3], 10, 64)
		switch contentOf(path, nil) {
		case whole:
			if size > maxFileBytes {
				size = 0
			}
			if kept += size; kept > maxKeptBytes {
				return fmt.Errorf("configuration files exceed %d bytes", maxKeptBytes)
			}
		case head:
			if heads >= maxHeadBytes || skippedByWalk(path) {
				size = 0
			}
			size = min(size, headBytes)
			heads += size
		default:
			size = 0
		}
		if size == 0 {
			if err := writeFile(target, nil, 0); err != nil {
				return err
			}
			continue
		}
		blobs = append(blobs, blob{fields[2], target, size})
	}
	return readBlobs(ctx, dir, blobs)
}

// readBlobs streams every blob through one cat-file process, writing the
// first size bytes of each to its target.
func readBlobs(ctx context.Context, dir string, blobs []blob) error {
	if len(blobs) == 0 {
		return nil
	}
	var names bytes.Buffer
	for _, b := range blobs {
		names.WriteString(b.object + "\n")
	}
	cmd := gitCommand(ctx, dir, &names, "cat-file", "--batch")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	reader := bufio.NewReader(stdout)
	for _, b := range blobs {
		if err = copyBlob(reader, b); err != nil {
			break
		}
	}
	if err != nil {
		_ = cmd.Process.Kill()
	}
	return errors.Join(err, cmd.Wait())
}

func copyBlob(r *bufio.Reader, b blob) error {
	header, err := r.ReadString('\n')
	if err != nil {
		return err
	}
	fields := strings.Fields(header)
	if len(fields) != 3 || fields[1] != "blob" {
		return fmt.Errorf("git cat-file: unexpected %q", strings.TrimSpace(header))
	}
	length, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil {
		return err
	}
	if err := writeFile(b.target, r, b.size); err != nil {
		return err
	}
	_, err = io.CopyN(io.Discard, r, length-b.size+1)
	return err
}

func git(ctx context.Context, dir string, stdin io.Reader, args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := gitCommand(ctx, dir, stdin, args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func gitCommand(ctx context.Context, dir string, stdin io.Reader, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Stdin = stdin
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	return cmd
}
