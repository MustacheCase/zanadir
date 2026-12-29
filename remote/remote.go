// Package remote fetches a repository from its host so it can be scanned
// without a clone.
package remote

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/utils"
)

// Repository is a GitHub repository and, optionally, the ref to scan.
type Repository struct {
	Owner string
	Name  string
	// Ref is a branch, tag or commit; empty means the default branch.
	Ref string
}

func (r Repository) String() string {
	s := "github.com/" + r.Owner + "/" + r.Name
	if r.Ref != "" {
		s += "@" + r.Ref
	}
	return s
}

// GitHub owner names are letters, digits and hyphens; repository names may
// also hold dots and underscores.
var (
	ownerPart = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
	namePart  = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	refPart   = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
)

// Parse reads github.com/owner/name, with or without https:// and .git, or
// the owner/name shorthand, each optionally followed by @ref.
func Parse(s string) (Repository, error) {
	raw := s
	s = strings.TrimSpace(s)
	for _, prefix := range []string{"https://", "http://", "git@github.com:", "ssh://git@"} {
		if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
			s = s[len(prefix):]
			if prefix == "git@github.com:" {
				s = "github.com/" + s
			}
			break
		}
	}
	var repo Repository
	if i := strings.LastIndex(s, "@"); i >= 0 {
		s, repo.Ref = s[:i], s[i+1:]
		if repo.Ref == "" {
			return Repository{}, fmt.Errorf("%q names no ref after @: give a branch, tag or commit, or leave out @ for the default branch", raw)
		}
	}
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")

	parts := strings.Split(s, "/")
	if len(parts) == 3 {
		if !strings.EqualFold(parts[0], "github.com") {
			return Repository{}, fmt.Errorf("%q: only github.com repositories can be scanned without a clone", raw)
		}
		parts = parts[1:]
	}
	if len(parts) != 2 || !ownerPart.MatchString(parts[0]) || !namePart.MatchString(parts[1]) || strings.Trim(parts[1], ".") == "" {
		return Repository{}, fmt.Errorf("%q is not a repository: expected github.com/owner/name", raw)
	}
	if repo.Ref != "" && (!refPart.MatchString(repo.Ref) || strings.Contains(repo.Ref, "..")) {
		return Repository{}, fmt.Errorf("%q is not a branch, tag or commit", repo.Ref)
	}
	repo.Owner, repo.Name = parts[0], parts[1]
	return repo, nil
}

// Token is the GitHub token from the environment, if any: GITHUB_TOKEN, as
// in Actions, or GH_TOKEN, as the gh CLI sets it.
func Token() string {
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		return token
	}
	return os.Getenv("GH_TOKEN")
}

// apiBase, rawBase and client are replaced in tests.
var (
	apiBase = "https://api.github.com"
	rawBase = "https://raw.githubusercontent.com"
	client  = &http.Client{Timeout: 5 * time.Minute}
)

// Limits on what one archive may unpack to, since a tarball is untrusted
// input. Variables so tests can lower them.
var (
	maxFiles           = 200_000
	maxFileBytes int64 = 4 << 20
	maxKeptBytes int64 = 256 << 20
	maxHeadBytes int64 = 64 << 20
	maxJSONBytes int64 = 64 << 20
)

// headBytes is as much of a JSON file as IaC detection reads.
const headBytes = 32 << 10

const tooLarge = "clone it and scan with --dir"

type content int

const (
	placeholder content = iota
	head
	whole
)

// Options says what a fetch keeps beyond the files a CI scan reads.
type Options struct {
	// Skills keeps every file of each agent skill, for the skills command.
	Skills bool
}

// Fetch downloads the repository into a new temporary directory, which the
// returned function removes. Only files zanadir reads keep their contents;
// every other file is an empty placeholder, since category gating and
// language detection look at names alone.
func Fetch(repo Repository, token string) (string, func(), error) {
	return FetchContext(context.Background(), repo, token)
}

// FetchContext is Fetch, abandoned when ctx is done; the directory is then
// removed like on any other failure.
func FetchContext(ctx context.Context, repo Repository, token string) (string, func(), error) {
	return FetchWith(ctx, repo, token, Options{})
}

// FetchWith is FetchContext, keeping what opts asks for too.
func FetchWith(ctx context.Context, repo Repository, token string, opts Options) (string, func(), error) {
	dir, err := os.MkdirTemp("", "zanadir-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }

	// The scanner accepts git repositories only; the history is never read.
	err = os.Mkdir(filepath.Join(dir, ".git"), 0o755)
	if err == nil {
		recordDefaultBranch(ctx, repo, token, dir)
		dependabot := recordWorkflows(ctx, repo, token, dir)
		skills, listErr := fetchFiles(ctx, repo, token, dir, opts)
		if listErr != nil {
			err = resetTo(dir)
			// The archive alone cannot say where skills are.
			if !archiveFallback || (opts.Skills && skills == nil) {
				err = fmt.Errorf("reading %s: %w", repo, listErr)
			}
			if err == nil {
				err = download(ctx, repo, token, dir, skills)
			}
			if err == nil {
				err = restoreExportIgnored(ctx, repo, token, dir, skills)
			}
		}
		if err == nil {
			recordDependabotSecurityUpdates(ctx, repo, token, dir, dependabot)
		}
	}
	if err != nil {
		cleanup()
		return "", nil, err
	}
	return dir, cleanup, nil
}

// resetTo empties dir but for the .git marker, so the archive can be
// unpacked over whatever fetchFiles left half-written.
func resetTo(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == ".git" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// Above this many downloads a repository is fetched as one archive instead.
// A web page cannot fetch the archive (codeload sends it no CORS header), so
// remote_js.go turns the fallback off.
var (
	maxBuildFiles   = 200
	maxFetches      = 1000
	archiveFallback = true
)

const fetchWorkers = 32

var commitSHA = regexp.MustCompile(`^[0-9a-f]{40}(?:[0-9a-f]{24})?$`)

type treeEntry struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

type fetch struct {
	path, target string
	size         int64
}

// fetchFiles lists the repository's files with one API call and downloads
// only the contents zanadir reads, pinned to one commit. Any failure leaves
// the archive to do the job, with the skill directories the list showed.
func fetchFiles(ctx context.Context, repo Repository, token, dir string, opts Options) (skillDirs, error) {
	sha, err := resolveCommit(ctx, repo, token)
	if err != nil {
		return nil, err
	}
	var tree struct {
		Tree      []treeEntry `json:"tree"`
		Truncated bool        `json:"truncated"`
	}
	if err := getJSON(ctx, fmt.Sprintf("%s/repos/%s/%s/git/trees/%s?recursive=1", apiBase, repo.Owner, repo.Name, sha), token, &tree); err != nil {
		return nil, err
	}
	if tree.Truncated {
		return nil, errors.New("the file list is truncated")
	}
	var skills skillDirs
	if opts.Skills {
		skills = findSkills(tree.Tree)
	}

	var fetches, builds []fetch
	deep := deepBuildFiles(tree.Tree)
	files, kept, heads, buildBytes := 0, int64(0), int64(0), int64(0)
	for _, entry := range tree.Tree {
		first, _, _ := strings.Cut(entry.Path, "/")
		if entry.Type != "blob" || entry.Mode == "120000" || strings.EqualFold(first, ".git") {
			continue
		}
		target, err := within(dir, entry.Path)
		if err != nil {
			return skills, err
		}
		if files++; files > maxFiles {
			return skills, fmt.Errorf("more than %d files", maxFiles)
		}
		var size int64
		switch contentOf(entry.Path, skills) {
		case whole:
			if entry.Size <= maxFileBytes && (!deep[entry.Path] || skills.holds(entry.Path)) {
				size = entry.Size
			}
			// Build files wait until everything else has had its share of the limits.
			if size > 0 && isBuildFile(entry.Path) && !skills.holds(entry.Path) {
				builds = append(builds, fetch{entry.Path, target, size})
				buildBytes += size
				continue
			}
			if kept += size; kept > maxKeptBytes {
				return skills, fmt.Errorf("configuration files exceed %d bytes", maxKeptBytes)
			}
		case head:
			// IaC detection skips these directories, so their heads go unread.
			if heads < maxHeadBytes && !skippedByWalk(entry.Path) {
				size = min(entry.Size, headBytes)
				heads += size
			}
		}
		if size == 0 {
			if err := writeFile(target, nil, 0); err != nil {
				return skills, err
			}
			continue
		}
		if fetches = append(fetches, fetch{entry.Path, target, size}); len(fetches) > maxFetches {
			return skills, fmt.Errorf("more than %d files to download", maxFetches)
		}
	}
	// All the build files or none. They must not push a repository over a limit
	// it is within without them.
	if len(fetches)+len(builds) <= maxFetches && kept+buildBytes <= maxKeptBytes {
		fetches = append(fetches, builds...)
	} else {
		for _, build := range builds {
			if err := writeFile(build.target, nil, 0); err != nil {
				return skills, err
			}
		}
	}
	return skills, downloadFiles(ctx, repo, token, sha, fetches)
}

func skippedByWalk(name string) bool {
	parts := strings.Split(name, "/")
	return slices.ContainsFunc(parts[:len(parts)-1], func(part string) bool {
		return strings.HasPrefix(part, ".") || utils.IsDependencyDir(part) || utils.IsTestDir(part)
	})
}

func resolveCommit(ctx context.Context, repo Repository, token string) (string, error) {
	ref := (&url.URL{Path: cmp.Or(repo.Ref, "HEAD")}).EscapedPath()
	resp, err := request(ctx, fmt.Sprintf("%s/repos/%s/%s/commits/%s", apiBase, repo.Owner, repo.Name, ref), token, "application/vnd.github.sha", "")
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128))
	if err != nil {
		return "", err
	}
	if sha := strings.TrimSpace(string(body)); resp.StatusCode == http.StatusOK && commitSHA.MatchString(sha) {
		return sha, nil
	}
	return "", fmt.Errorf("resolving %s: GitHub answered %s", repo, resp.Status)
}

// downloadFiles runs the downloads side by side. The first failure cancels
// the rest, which then fail at once.
func downloadFiles(ctx context.Context, repo Repository, token, sha string, fetches []fetch) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	slots := make(chan struct{}, fetchWorkers)
	var wg sync.WaitGroup
	for _, f := range fetches {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			endpoint := fmt.Sprintf("%s/%s/%s/%s/%s", rawBase, repo.Owner, repo.Name, sha, (&url.URL{Path: f.path}).EscapedPath())
			if err := fetchRange(ctx, endpoint, token, f.target, f.size); err != nil {
				cancel(err)
			}
		})
	}
	wg.Wait()
	return context.Cause(ctx)
}

// recordDefaultBranch writes origin/HEAD as git clone would, so grading reads
// the default branch of a fetched repository as it does a checkout's. A
// failure leaves it unset, and grading falls back to common names.
func recordDefaultBranch(ctx context.Context, repo Repository, token, dir string) {
	var info struct {
		DefaultBranch string `json:"default_branch"`
	}
	if getJSON(ctx, fmt.Sprintf("%s/repos/%s/%s", apiBase, repo.Owner, repo.Name), token, &info) != nil || info.DefaultBranch == "" {
		return
	}
	head := "ref: refs/remotes/origin/" + info.DefaultBranch + "\n"
	_ = writeFile(filepath.Join(dir, ".git", "refs", "remotes", "origin", "HEAD"), strings.NewReader(head), int64(len(head)))
}

// maxWorkflowPages bounds the workflow listing, at 100 workflows a page.
const maxWorkflowPages = 10

// codeScanningWorkflow is the dynamic workflow code scanning's default setup
// runs, which no file in the repository shows.
const codeScanningWorkflow = "dynamic/github-code-scanning/codeql"

const dependabotSecurityUpdatesWorkflow = "dynamic/dependabot/dependabot-updates"

// recordWorkflows writes models.DisabledWorkflowsFile, and
// models.CodeScanningFile when default setup is on. A failure leaves them
// unwritten, and every workflow counts as enabled. It returns the active
// Dependabot security updates workflow ID, or zero if it is absent or unknown.
func recordWorkflows(ctx context.Context, repo Repository, token, dir string) int64 {
	var disabled []string
	codeScanning := int64(0)
	dependabot := int64(0)
	for page, seen := 1, 0; page <= maxWorkflowPages; page++ {
		var list struct {
			TotalCount int `json:"total_count"`
			Workflows  []struct {
				ID    int64  `json:"id"`
				Path  string `json:"path"`
				State string `json:"state"`
			} `json:"workflows"`
		}
		endpoint := fmt.Sprintf("%s/repos/%s/%s/actions/workflows?per_page=100&page=%d", apiBase, repo.Owner, repo.Name, page)
		if getJSON(ctx, endpoint, token, &list) != nil {
			return 0
		}
		for _, workflow := range list.Workflows {
			if strings.HasPrefix(workflow.State, "disabled") {
				disabled = append(disabled, workflow.Path)
			} else if workflow.Path == codeScanningWorkflow {
				codeScanning = workflow.ID
			}
			if workflow.Path == dependabotSecurityUpdatesWorkflow && workflow.State == "active" {
				dependabot = workflow.ID
			}
		}
		seen += len(list.Workflows)
		if len(list.Workflows) == 0 || seen >= list.TotalCount {
			break
		}
	}
	if codeScanning != 0 {
		writeLines(dir, models.CodeScanningFile, codeScanningLanguages(ctx, repo, token, codeScanning))
	}
	if len(disabled) > 0 {
		writeLines(dir, models.DisabledWorkflowsFile, disabled)
	}
	return dependabot
}

var dependabotRun = regexp.MustCompile(`^(\S+) in (\S+) for `)

// Run titles use Dependabot's internal package-manager names. The marker uses
// package-ecosystem names, like dependabot.yml and the parser's tooling filter.
// See dependabot-core/common/lib/dependabot/config/file.rb's PACKAGE_MANAGER_LOOKUP.
var dependabotEcosystems = map[string]string{
	"github_actions": "github-actions",
	"npm_and_yarn":   "npm",
	"go_modules":     "gomod",
	"submodules":     "gitsubmodule",
	"hex":            "mix",
	"docker_compose": "docker-compose",
	"dotnet_sdk":     "dotnet-sdk",
	"pre_commit":     "pre-commit",
	"rust_toolchain": "rust-toolchain",
}

// recordDependabotSecurityUpdates records ecosystems only when no explicit
// configuration exists, after archive fallback has restored export-ignored files.
func recordDependabotSecurityUpdates(ctx context.Context, repo Repository, token, dir string, workflow int64) {
	if workflow == 0 || utils.FirstFile(dir, ".github/dependabot.yml", ".github/dependabot.yaml") != "" {
		return
	}
	var runs struct {
		Runs []struct {
			DisplayTitle string `json:"display_title"`
			Name         string `json:"name"`
		} `json:"workflow_runs"`
	}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/actions/workflows/%d/runs?per_page=100", apiBase, repo.Owner, repo.Name, workflow)
	var ecosystems []string
	if getJSON(ctx, endpoint, token, &runs) == nil {
		for _, run := range runs.Runs {
			match := dependabotRun.FindStringSubmatch(run.DisplayTitle)
			if match == nil {
				match = dependabotRun.FindStringSubmatch(run.Name)
			}
			if match != nil {
				ecosystems = append(ecosystems, cmp.Or(dependabotEcosystems[match[1]], match[1]))
			}
		}
	}
	slices.Sort(ecosystems)
	writeLines(dir, models.DependabotSecurityUpdatesFile, slices.Compact(ecosystems))
}

var analyzeJob = regexp.MustCompile(`^Analyze \((.+)\)$`)

// codeScanningLanguages reads the languages off the jobs of default setup's
// latest run, one "Analyze (go)" job a language. Nil means unknown.
func codeScanningLanguages(ctx context.Context, repo Repository, token string, workflow int64) []string {
	base := fmt.Sprintf("%s/repos/%s/%s/actions", apiBase, repo.Owner, repo.Name)
	var runs struct {
		Runs []struct {
			ID int64 `json:"id"`
		} `json:"workflow_runs"`
	}
	if getJSON(ctx, fmt.Sprintf("%s/workflows/%d/runs?per_page=1", base, workflow), token, &runs) != nil || len(runs.Runs) == 0 {
		return nil
	}
	var jobs struct {
		Jobs []struct {
			Name string `json:"name"`
		} `json:"jobs"`
	}
	if getJSON(ctx, fmt.Sprintf("%s/runs/%d/jobs?per_page=100", base, runs.Runs[0].ID), token, &jobs) != nil {
		return nil
	}
	var languages []string
	for _, job := range jobs.Jobs {
		if m := analyzeJob.FindStringSubmatch(job.Name); m != nil {
			languages = append(languages, m[1])
		}
	}
	return languages
}

func writeLines(dir, name string, lines []string) {
	body := strings.Join(lines, "\n")
	if body != "" {
		body += "\n"
	}
	_ = writeFile(filepath.Join(dir, filepath.FromSlash(name)), strings.NewReader(body), int64(len(body)))
}

func download(ctx context.Context, repo Repository, token, dir string, skills skillDirs) error {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/tarball", apiBase, repo.Owner, repo.Name)
	if repo.Ref != "" {
		endpoint += "/" + (&url.URL{Path: repo.Ref}).EscapedPath()
	}
	resp, err := get(ctx, endpoint, token)
	if err != nil {
		return downloadFailed(repo, err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusUnprocessableEntity:
		return fmt.Errorf("GitHub could not produce an archive of %s (%s), which usually means the repository is too large; %s", repo, resp.Status, tooLarge)
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("%s was not found: check the name, or set GITHUB_TOKEN if it is private", repo)
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("GitHub refused %s (%s): the token may be invalid, or the rate limit for requests without GITHUB_TOKEN was reached", repo, resp.Status)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("downloading %s: %s", repo, resp.Status)
	}
	if err := extract(resp.Body, dir, skills); err != nil {
		return downloadFailed(repo, err)
	}
	return nil
}

func downloadFailed(repo Repository, err error) error {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("downloading %s took longer than %s, which usually means the repository is too large; %s", repo, client.Timeout, tooLarge)
	}
	return fmt.Errorf("downloading %s: %w", repo, err)
}

func get(ctx context.Context, endpoint, token string) (*http.Response, error) {
	return request(ctx, endpoint, token, "application/vnd.github+json", "")
}

func request(ctx context.Context, endpoint, token, accept, byteRange string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "zanadir")
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	return resp, redacted(err)
}

// redacted drops the query from a failed request's URL: GitHub redirects a
// private archive to a URL whose query holds a short-lived token.
func redacted(err error) error {
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		return err
	}
	u, parseErr := url.Parse(urlErr.URL)
	if parseErr != nil || (u.RawQuery == "" && u.User == nil) {
		return err
	}
	u.RawQuery, u.User = "", nil
	return &url.Error{Op: urlErr.Op, URL: u.String(), Err: urlErr.Err}
}

// restoreExportIgnored puts back what the archive left out. GitHub builds it
// with git archive, which drops every path .gitattributes marks
// export-ignore; projects often mark .github that way, and the archive alone
// then reads as a repository with no CI. .gitattributes often leaves itself
// out too, so it is fetched when the archive lacks it. The tree lists every
// file, so each missing one is written: with its contents if zanadir reads
// them, as a placeholder otherwise.
func restoreExportIgnored(ctx context.Context, repo Repository, token, dir string, skills skillDirs) error {
	ref := (&url.URL{Path: cmp.Or(repo.Ref, "HEAD")}).EscapedPath()
	raw := func(path string) string {
		return fmt.Sprintf("%s/%s/%s/%s/%s", rawBase, repo.Owner, repo.Name, ref, (&url.URL{Path: path}).EscapedPath())
	}
	attributes, err := os.ReadFile(filepath.Join(dir, ".gitattributes"))
	if err != nil {
		attributes, err = fetchAttributes(ctx, raw(".gitattributes"), token)
	}
	if err != nil || !bytes.Contains(attributes, []byte("export-ignore")) {
		return err
	}
	failed := func(err error) error {
		return fmt.Errorf("%s leaves files out of its archive (export-ignore), and fetching them failed: %w; "+
			"set GITHUB_TOKEN, or scan a checkout with --dir", repo, err)
	}

	var tree struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
			Size int64  `json:"size"`
		} `json:"tree"`
	}
	if err := getJSON(ctx, fmt.Sprintf("%s/repos/%s/%s/git/trees/%s?recursive=1", apiBase, repo.Owner, repo.Name, ref), token, &tree); err != nil {
		return failed(err)
	}
	files, kept := 0, int64(0)
	for _, entry := range tree.Tree {
		target, err := within(dir, entry.Path)
		if err != nil {
			return err
		}
		if entry.Type != "blob" || exists(target) {
			continue
		}
		if files++; files > maxFiles {
			return fmt.Errorf("the repository has more than %d files; %s", maxFiles, tooLarge)
		}
		// A project that leaves its tests out of the archive has thousands of
		// fixtures, so none is fetched.
		if contentOf(entry.Path, skills) != whole || entry.Size > maxFileBytes || underTests(entry.Path) {
			err = writeFile(target, nil, 0)
		} else if kept += entry.Size; kept > maxKeptBytes {
			return fmt.Errorf("the repository's configuration files exceed %d bytes; %s", maxKeptBytes, tooLarge)
		} else {
			err = fetchFile(ctx, raw(entry.Path), token, target, entry.Size)
		}
		if err != nil {
			return failed(err)
		}
	}
	return nil
}

func getJSON(ctx context.Context, endpoint, token string, out any) error {
	resp, err := get(ctx, endpoint, token)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub answered %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxJSONBytes)).Decode(out)
}

func fetchFile(ctx context.Context, endpoint, token, target string, size int64) error {
	resp, err := get(ctx, endpoint, token)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub answered %s for %s", resp.Status, endpoint)
	}
	return writeFile(target, resp.Body, size)
}

// fetchRange downloads the first size bytes of a file.
func fetchRange(ctx context.Context, endpoint, token, target string, size int64) error {
	resp, err := request(ctx, endpoint, token, "*/*", fmt.Sprintf("bytes=0-%d", size-1))
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("GitHub answered %s for %s", resp.Status, endpoint)
	}
	return writeFile(target, resp.Body, size)
}

// fetchAttributes reads a .gitattributes the archive left out; a repository
// without one has nothing to restore.
func fetchAttributes(ctx context.Context, endpoint, token string) ([]byte, error) {
	resp, err := get(ctx, endpoint, token)
	if err != nil {
		return nil, fmt.Errorf("checking for files the archive leaves out: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		return io.ReadAll(io.LimitReader(resp.Body, maxFileBytes))
	case http.StatusNotFound:
		return nil, nil
	}
	return nil, fmt.Errorf("checking for files the archive leaves out: GitHub answered %s", resp.Status)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// contentOf says how much of a file zanadir reads: CI and build files, the
// root lockfiles and files of the skills asked for whole, the head of other
// JSON for IaC detection, else only the name.
func contentOf(name string, skills skillDirs) content {
	if keepContent(name) || skills.holds(name) {
		return whole
	}
	if ext := strings.ToLower(filepath.Ext(name)); ext == ".json" || ext == ".json5" {
		return head
	}
	return placeholder
}

// ReadsFile says whether a scan reads the contents of the file at name, a
// slash-separated path from the repository root.
func ReadsFile(name string) bool {
	return keepContent(name)
}

func keepContent(name string) bool {
	if slices.Contains(strings.Split(filepath.ToSlash(name), "/"), ".make") {
		return true
	}
	// Only the root lockfiles are read; a monorepo can hold hundreds more.
	if rel := filepath.ToSlash(name); rel == "uv.lock" || rel == "package-lock.json" {
		return true
	}
	base := strings.ToLower(filepath.Base(name))
	switch filepath.Ext(base) {
	case ".yml", ".yaml", ".mk", ".sh", ".bash", ".bat", ".cmd":
		return true
	}
	switch base {
	case ".renovaterc", ".renovaterc.json", ".renovaterc.json5", "renovate.json", "renovate.json5", "tox.ini", ".gitattributes", "package.json":
		return true
	}
	if isBuildFile(base) {
		return true
	}
	// Makefile.common and the like are included by the Makefile.
	return strings.HasPrefix(base, "jenkinsfile") || strings.HasPrefix(base, "makefile") || strings.HasPrefix(base, "gnumakefile")
}

// isBuildFile matches the Gradle and Maven files grading reads settings from.
func isBuildFile(name string) bool {
	switch strings.ToLower(path.Base(name)) {
	case "build.gradle", "build.gradle.kts", "pom.xml":
		return true
	}
	return false
}

// deepBuildFiles are the build files not downloaded: those of dependencies and
// test data, and all of them in a repository with more than a download can
// take. Reading only some would miss what the others say and grade wrongly,
// while reading none only leaves the settings unreported.
func deepBuildFiles(tree []treeEntry) map[string]bool {
	deep := map[string]bool{}
	var names []string
	for _, entry := range tree {
		if entry.Type != "blob" || !isBuildFile(entry.Path) {
			continue
		}
		dirs := strings.Split(path.Dir(entry.Path), "/")
		if slices.ContainsFunc(dirs, func(dir string) bool {
			return utils.IsDependencyDir(dir) || dir == "testdata" || dir == "fixtures"
		}) {
			deep[entry.Path] = true
			continue
		}
		names = append(names, entry.Path)
	}
	if len(names) > maxBuildFiles {
		for _, name := range names {
			deep[name] = true
		}
	}
	return deep
}

// extract unpacks a GitHub tarball, whose entries sit under one top-level
// directory, into dir. Only regular files and directories are written; an
// entry that would land outside dir is an error.
func extract(r io.Reader, dir string, skills skillDirs) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("reading the archive: %w", err)
	}
	archive := tar.NewReader(gz)

	files, kept, heads := 0, int64(0), int64(0)
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading the archive: %w", err)
		}

		// A repository's own .git would collide with the marker Fetch made.
		_, name, _ := strings.Cut(header.Name, "/")
		if first, _, _ := strings.Cut(name, "/"); name == "" || strings.EqualFold(first, ".git") {
			continue
		}
		target, err := within(dir, name)
		if err != nil {
			return err
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if files++; files > maxFiles {
				return fmt.Errorf("the archive has more than %d files; %s", maxFiles, tooLarge)
			}
			// A repository of JSON data runs out of heads rather than failing.
			var size int64
			switch contentOf(name, skills) {
			case whole:
				if header.Size <= maxFileBytes {
					size = header.Size
				}
				if kept += size; kept > maxKeptBytes {
					return fmt.Errorf("the archive's configuration files exceed %d bytes; %s", maxKeptBytes, tooLarge)
				}
			case head:
				if heads < maxHeadBytes {
					size = min(header.Size, headBytes)
					heads += size
				}
			}
			if err := writeFile(target, archive, size); err != nil {
				return err
			}
		}
	}
}

// skillDirs are the directories holding a SKILL.md, the files the skills
// command reads. The root is "." and then only SKILL.md and scripts count,
// as for a checkout. Nil means skills were not asked for.
type skillDirs map[string]bool

// findSkills finds skills as skills.Discover does, skipping dependency and
// test directories.
func findSkills(entries []treeEntry) skillDirs {
	found := skillDirs{}
	for _, entry := range entries {
		if entry.Type == "blob" && path.Base(entry.Path) == "SKILL.md" && !skippedForSkills(entry.Path) {
			found[path.Dir(entry.Path)] = true
		}
	}
	return found
}

func skippedForSkills(name string) bool {
	parts := strings.Split(name, "/")
	return slices.ContainsFunc(parts[:len(parts)-1], func(part string) bool {
		return utils.IsDependencyDir(part) || utils.IsTestDir(part)
	})
}

func (s skillDirs) holds(name string) bool {
	if len(s) == 0 {
		return false
	}
	if s["."] && (name == "SKILL.md" || strings.HasPrefix(name, "scripts/")) {
		return true
	}
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if s[dir] {
			return true
		}
	}
	return false
}

func underTests(name string) bool {
	return slices.ContainsFunc(strings.Split(name, "/"), utils.IsTestDir)
}

// within joins name onto dir, refusing a name that is absolute, rooted, names
// a drive (Windows' \x and C:x) or resolves outside dir.
func within(dir, name string) (string, error) {
	local := filepath.FromSlash(name)
	target := filepath.Join(dir, local)
	if filepath.IsAbs(local) || strings.HasPrefix(local, string(filepath.Separator)) || filepath.VolumeName(local) != "" ||
		!strings.HasPrefix(target, filepath.Clean(dir)+string(filepath.Separator)) {
		return "", fmt.Errorf("the archive has an entry outside the repository: %q", name)
	}
	return target, nil
}

func writeFile(path string, r io.Reader, size int64) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.CopyN(f, r, size)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}
