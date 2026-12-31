package remote

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MustacheCase/zanadir/internal/testrepo"
	"github.com/MustacheCase/zanadir/language"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/parser"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	for in, want := range map[string]Repository{
		"github.com/cli/cli":                  {Owner: "cli", Name: "cli"},
		"https://github.com/cli/cli.git":      {Owner: "cli", Name: "cli"},
		"http://GitHub.com/psf/requests/":     {Owner: "psf", Name: "requests"},
		"cli/cli":                             {Owner: "cli", Name: "cli"},
		"github.com/cli/cli@v2.60.0":          {Owner: "cli", Name: "cli", Ref: "v2.60.0"},
		"expressjs/express@feature/x-1":       {Owner: "expressjs", Name: "express", Ref: "feature/x-1"},
		" github.com/a-b/c_d.e@0123abc ":      {Owner: "a-b", Name: "c_d.e", Ref: "0123abc"},
		"github.com/MustacheCase/zanadir.git": {Owner: "MustacheCase", Name: "zanadir"},
		"HTTPS://github.com/cli/cli":          {Owner: "cli", Name: "cli"},
		"git@github.com:cli/cli.git":          {Owner: "cli", Name: "cli"},
		"ssh://git@github.com/cli/cli":        {Owner: "cli", Name: "cli"},
	} {
		got, err := Parse(in)
		if assert.NoError(t, err, in) {
			assert.Equal(t, want, got, in)
		}
	}

	for in, msg := range map[string]string{
		"gitlab.com/group/project":   "only github.com",
		"cli":                        "not a repository",
		"github.com/cli":             "not a repository",
		"github.com/cli/cli/tree/x":  "not a repository",
		"github.com/../etc":          "not a repository",
		"github.com/cli/cli@../../x": "not a branch",
		"github.com/cli/cli@a b":     "not a branch",
		"github.com/cli/cli@x?y=z":   "not a branch",
		"a/..":                       "not a repository",
		"a/.":                        "not a repository",
		"a/b@":                       "names no ref after @",
	} {
		_, err := Parse(in)
		assert.ErrorContains(t, err, msg, in)
	}
}

func TestRepositoryString(t *testing.T) {
	assert.Equal(t, "github.com/cli/cli", Repository{Owner: "cli", Name: "cli"}.String())
	assert.Equal(t, "github.com/cli/cli@v2", Repository{Owner: "cli", Name: "cli", Ref: "v2"}.String())
}

// entry is one member of a test tarball.
type entry struct {
	name     string
	body     string
	typeflag byte
	size     int64
}

func tarball(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		typeflag := e.typeflag
		if typeflag == 0 {
			typeflag = tar.TypeReg
		}
		size := int64(len(e.body))
		if e.size > 0 {
			size = e.size
		}
		h := &tar.Header{Name: e.name, Typeflag: typeflag, Mode: 0o644, Size: size, Linkname: "/etc/passwd"}
		switch typeflag {
		case tar.TypeXGlobalHeader:
			h = &tar.Header{Typeflag: typeflag, PAXRecords: map[string]string{"comment": "abc"}}
		case tar.TypeReg:
		default:
			h.Size = 0
		}
		require.NoError(t, tw.WriteHeader(h))
		if typeflag == tar.TypeReg {
			_, err := tw.Write([]byte(e.body))
			require.NoError(t, err)
		}
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

// serve stands a fake GitHub up for one test and returns what the API was
// asked. Its raw host has no files, so nothing is restored.
func serve(t *testing.T, status int, body []byte) *http.Request {
	t.Helper()
	got := &http.Request{}
	github(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/raw/") {
			http.NotFound(w, r)
			return
		}
		*got = *r.Clone(r.Context())
		w.WriteHeader(status)
		_, _ = w.Write(body)
	})
	return got
}

// github points the API and the raw host at handler for one test.
func github(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	oldAPI, oldRaw := apiBase, rawBase
	apiBase, rawBase = server.URL, server.URL+"/raw"
	t.Cleanup(func() { apiBase, rawBase = oldAPI, oldRaw })
}

// routes answers each path with a status and body, and 404 for any other.
func routes(t *testing.T, answers map[string]string) func() []string {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	github(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		answer, ok := answers[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		status, body, _ := strings.Cut(answer, " ")
		code, _ := strconv.Atoi(status)
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	})
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
}

func TestFetchKeepsWhatZanadirReads(t *testing.T) {
	req := serve(t, http.StatusOK, tarball(t,
		entry{name: "pax_global_header", typeflag: tar.TypeXGlobalHeader},
		entry{name: "owner-repo-abc/", typeflag: tar.TypeDir},
		entry{name: "owner-repo-abc/.github/workflows/ci.yml", body: "on: push\n"},
		entry{name: "owner-repo-abc/Jenkinsfile.release", body: "sh 'make'\n"},
		entry{name: "owner-repo-abc/.renovaterc", body: "{}"},
		entry{name: "owner-repo-abc/Makefile", body: "lint:\n"},
		entry{name: "owner-repo-abc/mk/ci.mk", body: "ci:\n"},
		entry{name: "owner-repo-abc/Makefile.common", body: "common:\n"},
		entry{name: "owner-repo-abc/tox.ini", body: "[tox]\n"},
		entry{name: "owner-repo-abc/uv.lock", body: "version = 1\n"},
		entry{name: "owner-repo-abc/libs/pkg/uv.lock", body: "version = 1\n"},
		entry{name: "owner-repo-abc/package-lock.json", body: strings.Repeat(" ", headBytes) + `{"lockfileVersion": 3}`},
		entry{name: "owner-repo-abc/web/package-lock.json", body: strings.Repeat(" ", headBytes) + `{"lockfileVersion": 3}`},
		entry{name: "owner-repo-abc/scripts/lint.sh", body: "golangci-lint run\n"},
		entry{name: "owner-repo-abc/make.bat", body: ":lint\r\ngolangci-lint run\r\n"},
		entry{name: "owner-repo-abc/build.CMD", body: "go test ./...\r\n"},
		entry{name: "owner-repo-abc/.make/main.go", body: "package main\n"},
		entry{name: "owner-repo-abc/tools/.make/go.mod", body: "module make\n"},
		entry{name: "owner-repo-abc/cmd/main.go", body: "package main\n"},
		entry{name: "owner-repo-abc/go.mod", body: "module x\n"},
		entry{name: "owner-repo-abc/requirements.txt", body: "requests\n"},
		entry{name: "owner-repo-abc/infra/main.tf", body: "resource {}\n"},
		entry{name: "owner-repo-abc/.github/renovate.json", body: `{"extends": ["config:base"]}`},
		entry{name: "owner-repo-abc/data/poems.json", body: strings.Repeat("x", headBytes+10)},
		entry{name: "owner-repo-abc/web/package.json", body: strings.Repeat(" ", headBytes) + `{"scripts": {}}`},
		entry{name: "owner-repo-abc/link", typeflag: tar.TypeSymlink},
	))

	dir, cleanup, err := Fetch(Repository{Owner: "owner", Name: "repo", Ref: "release/1.0"}, "secret")
	require.NoError(t, err)
	assert.Equal(t, "/repos/owner/repo/tarball/release/1.0", req.URL.Path)
	assert.Equal(t, "Bearer secret", req.Header.Get("Authorization"))

	read := func(rel string) string {
		data, err := os.ReadFile(filepath.Join(dir, rel))
		require.NoError(t, err, rel)
		return string(data)
	}
	assert.Equal(t, "on: push\n", read(".github/workflows/ci.yml"))
	assert.Equal(t, "sh 'make'\n", read("Jenkinsfile.release"))
	assert.Equal(t, "{}", read(".renovaterc"))
	assert.Equal(t, "lint:\n", read("Makefile"))
	assert.Equal(t, "ci:\n", read("mk/ci.mk"))
	assert.Equal(t, "common:\n", read("Makefile.common"))
	assert.Equal(t, "[tox]\n", read("tox.ini"))
	assert.Equal(t, "version = 1\n", read("uv.lock"), "dependency scanning reads its sources")
	assert.Empty(t, read("libs/pkg/uv.lock"), "only the root lockfile is read")
	assert.Equal(t, strings.Repeat(" ", headBytes)+`{"lockfileVersion": 3}`, read("package-lock.json"), "the root npm lockfile is read whole")
	assert.NotContains(t, read("web/package-lock.json"), "lockfileVersion", "a nested npm lockfile keeps only its head")
	assert.Equal(t, "golangci-lint run\n", read("scripts/lint.sh"), "shell scripts are followed")
	assert.Equal(t, ":lint\r\ngolangci-lint run\r\n", read("make.bat"), "and batch files")
	assert.Equal(t, "go test ./...\r\n", read("build.CMD"))
	assert.Equal(t, "package main\n", read(".make/main.go"))
	assert.Equal(t, "module make\n", read("tools/.make/go.mod"))
	assert.Empty(t, read("cmd/main.go"), "Go source outside .make is not read")
	assert.Empty(t, read("go.mod"), "only the name matters, so the content is not kept")
	assert.Empty(t, read("requirements.txt"), "ecosystem coverage only needs the manifest name")
	assert.Equal(t, []string{language.Go, language.JavaScript, language.Python}, language.Detect(dir), "remote placeholders preserve ecosystem detection")
	assert.Empty(t, read("infra/main.tf"))
	assert.Equal(t, `{"extends": ["config:base"]}`, read(".github/renovate.json"))
	assert.Len(t, read("data/poems.json"), headBytes, "of other JSON, only the head IaC detection reads")
	assert.Len(t, read("web/package.json"), headBytes+15, "package.json scripts are followed, so it is kept whole")
	assert.DirExists(t, filepath.Join(dir, ".git"))
	_, err = os.Lstat(filepath.Join(dir, "link"))
	assert.True(t, os.IsNotExist(err), "symlinks are never written")

	cleanup()
	assert.NoDirExists(t, dir)
}

func TestFetchWithoutTokenOrRef(t *testing.T) {
	req := serve(t, http.StatusOK, tarball(t, entry{name: "o-r-1/a.yml", body: "x: 1\n"}))
	_, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	require.NoError(t, err)
	defer cleanup()
	assert.Equal(t, "/repos/o/r/tarball", req.URL.Path)
	assert.Empty(t, req.Header.Get("Authorization"))
}

func TestFetchRefusesEntriesOutsideTheRepository(t *testing.T) {
	names := []string{"o-r-1/../../escaped.yml", "o-r-1/..", "o-r-1//etc/passwd"}
	if runtime.GOOS == "windows" {
		names = append(names, `o-r-1/\etc\passwd`, "o-r-1/C:x", `o-r-1/..\..\escaped.yml`)
	}
	for _, name := range names {
		serve(t, http.StatusOK, tarball(t, entry{name: name, body: "x"}))
		_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
		assert.ErrorContains(t, err, "outside the repository", name)
	}
}

func TestFetchLimits(t *testing.T) {
	defer func(files int, file, kept int64) { maxFiles, maxFileBytes, maxKeptBytes = files, file, kept }(maxFiles, maxFileBytes, maxKeptBytes)

	maxFiles = 1
	serve(t, http.StatusOK, tarball(t, entry{name: "o-r-1/a", body: "x"}, entry{name: "o-r-1/b", body: "y"}))
	_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.ErrorContains(t, err, "more than 1 files")

	maxFiles, maxFileBytes, maxKeptBytes = 10, 4, 6
	serve(t, http.StatusOK, tarball(t, entry{name: "o-r-1/big.yml", body: "toolong"}, entry{name: "o-r-1/a.yml", body: "abcd"}))
	dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	require.NoError(t, err)
	big, _ := os.ReadFile(filepath.Join(dir, "big.yml"))
	assert.Empty(t, big, "a file over the per-file limit becomes a placeholder")
	cleanup()

	serve(t, http.StatusOK, tarball(t, entry{name: "o-r-1/a.yml", body: "abcd"}, entry{name: "o-r-1/b.yml", body: "efgh"}))
	_, _, err = Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.ErrorContains(t, err, "exceed 6 bytes")
	assert.ErrorContains(t, err, "scan with --dir")
}

// A repository of JSON data used to fail on the limit for files zanadir
// never opens; past the budget for heads, the rest are placeholders.
func TestFetchRunsOutOfHeadsRatherThanFailing(t *testing.T) {
	defer func(heads int64) { maxHeadBytes = heads }(maxHeadBytes)
	maxHeadBytes = 5
	serve(t, http.StatusOK, tarball(t, entry{name: "o-r-1/a.json", body: "abcd"}, entry{name: "o-r-1/b.json", body: "efgh"}, entry{name: "o-r-1/c.json", body: "ijkl"}))
	dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	require.NoError(t, err)
	defer cleanup()
	for name, want := range map[string]string{"a.json": "abcd", "b.json": "efgh", "c.json": ""} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		assert.Equal(t, want, string(data), name)
	}
}

func TestFetchExplainsARepositoryTooLargeToArchive(t *testing.T) {
	serve(t, http.StatusUnprocessableEntity, nil)
	_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.ErrorContains(t, err, "GitHub could not produce an archive of github.com/o/r (422 Unprocessable Entity), which usually means the repository is too large; clone it and scan with --dir")
}

func TestFetchExplainsATimeout(t *testing.T) {
	old := client
	client = &http.Client{Timeout: 50 * time.Millisecond}
	defer func() { client = old }()
	github(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		time.Sleep(200 * time.Millisecond)
	})
	_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.ErrorContains(t, err, "took longer than 50ms, which usually means the repository is too large; clone it and scan with --dir")
}

func TestFetchReportsHTTPFailures(t *testing.T) {
	for status, msg := range map[int]string{
		http.StatusNotFound:            "was not found",
		http.StatusForbidden:           "rate limit",
		http.StatusUnauthorized:        "token may be invalid",
		http.StatusInternalServerError: "500",
	} {
		serve(t, status, nil)
		_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
		assert.ErrorContains(t, err, msg, status)
	}
}

func TestFetchReportsABrokenArchive(t *testing.T) {
	serve(t, http.StatusOK, []byte("not gzip"))
	_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.ErrorContains(t, err, "reading the archive")

	full := tarball(t, entry{name: "o-r-1/a.yml", body: "x: 1\n"})
	serve(t, http.StatusOK, full[:len(full)/2])
	_, _, err = Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.Error(t, err)
}

func TestFetchReportsAnUnreachableHost(t *testing.T) {
	old := apiBase
	apiBase = "http://127.0.0.1:1"
	defer func() { apiBase = old }()
	_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.ErrorContains(t, err, "downloading github.com/o/r")
}

func TestFetchSkipsTheArchivesOwnGitDirectory(t *testing.T) {
	serve(t, http.StatusOK, tarball(t, entry{name: "o-r-1/.git", body: "gitdir: elsewhere"}, entry{name: "o-r-1/.git/config", body: "x"}, entry{name: "o-r-1/.GIT/refs/remotes/origin/HEAD", body: ""}))
	dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	require.NoError(t, err)
	defer cleanup()
	assert.DirExists(t, filepath.Join(dir, ".git"))
	assert.NoFileExists(t, filepath.Join(dir, ".git", "config"))
	assert.NoDirExists(t, filepath.Join(dir, ".GIT", "refs"), "a case variant is skipped too, as it is .git on macOS and Windows")
}

// A file and a directory with the same name, either way round, cannot both
// be written; the archive is reported rather than half-written.
func TestFetchReportsEntriesThatCannotBeWritten(t *testing.T) {
	for _, entries := range [][]entry{
		{{name: "o-r-1/a", body: "x"}, {name: "o-r-1/a/b.yml", body: "y"}},
		{{name: "o-r-1/a", body: "x"}, {name: "o-r-1/a/", typeflag: tar.TypeDir}},
		{{name: "o-r-1/d/", typeflag: tar.TypeDir}, {name: "o-r-1/d", body: "x"}},
	} {
		serve(t, http.StatusOK, tarball(t, entries...))
		_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
		assert.Error(t, err, entries[1].name)
	}
}

func TestFetchReportsSetupFailures(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.Error(t, err, "no temporary directory")

	t.Setenv("TMPDIR", t.TempDir())
	old := apiBase
	apiBase = "://not a url"
	defer func() { apiBase = old }()
	_, _, err = Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.Error(t, err)
}

func TestToken(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	assert.Empty(t, Token())
	t.Setenv("GH_TOKEN", "gh")
	assert.Equal(t, "gh", Token())
	t.Setenv("GITHUB_TOKEN", "github")
	assert.Equal(t, "github", Token(), "GITHUB_TOKEN wins, as it does in Actions")
}

func tree(paths ...string) string {
	entries := make([]string, 0, len(paths))
	for _, p := range paths {
		kind, size := "blob", "8"
		if strings.HasSuffix(p, "/") {
			kind, p = "tree", strings.TrimSuffix(p, "/")
		}
		if name, n, ok := strings.Cut(p, "#"); ok {
			p, size = name, n
		}
		entries = append(entries, fmt.Sprintf(`{"path":%q,"type":%q,"size":%s}`, p, kind, size))
	}
	return "200 " + `{"tree":[` + strings.Join(entries, ",") + "]}"
}

// git archive leaves out what .gitattributes marks export-ignore, so a
// project that marks .github that way looked like one with no CI.
func TestFetchRestoresWhatTheArchiveLeavesOut(t *testing.T) {
	archive := tarball(t,
		entry{name: "o-r-1/.gitattributes", body: "/.github export-ignore\n/tests export-ignore\n"},
		entry{name: "o-r-1/keep.yml", body: "kept: true"},
	)
	asked := routes(t, map[string]string{
		"/repos/o/r/tarball":                     "200 " + string(archive),
		"/repos/o/r/git/trees/HEAD":              tree(".github/", ".github/workflows/ci.yml", "tests/fixtures/Dockerfile", "keep.yml", "big.yml#99999999", "src/Tests/Fixtures/config.yml", "bridge/composer.json"),
		"/raw/o/r/HEAD/.github/workflows/ci.yml": "200 on: push",
	})

	dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	require.NoError(t, err)
	defer cleanup()
	read := func(rel string) string {
		data, err := os.ReadFile(filepath.Join(dir, rel))
		require.NoError(t, err, rel)
		return string(data)
	}
	assert.Equal(t, "on: push", read(".github/workflows/ci.yml"))
	assert.Empty(t, read("tests/fixtures/Dockerfile"), "a file zanadir only looks at the name of is a placeholder")
	assert.Empty(t, read("big.yml"), "a file over the size limit is a placeholder")
	assert.Equal(t, "kept: true", read("keep.yml"), "a file the archive has is left alone")
	assert.NotContains(t, asked(), "/raw/o/r/HEAD/keep.yml")
	assert.Empty(t, read("src/Tests/Fixtures/config.yml"), "test fixtures are not fetched")
	assert.Empty(t, read("bridge/composer.json"), "nor JSON, of which only a head would be read")
	assert.NotContains(t, asked(), "/raw/o/r/HEAD/src/Tests/Fixtures/config.yml")
	assert.NotContains(t, asked(), "/raw/o/r/HEAD/bridge/composer.json")
}

// .gitattributes often leaves itself out, so it is fetched when missing.
func TestFetchReadsAGitattributesTheArchiveLeavesOut(t *testing.T) {
	routes(t, map[string]string{
		"/repos/o/r/tarball":                        "200 " + string(tarball(t, entry{name: "o-r-1/go.mod", body: "module x"})),
		"/raw/o/r/release/1.0/.gitattributes":       "200 .* export-ignore",
		"/repos/o/r/tarball/release/1.0":            "200 " + string(tarball(t, entry{name: "o-r-1/go.mod", body: "module x"})),
		"/repos/o/r/git/trees/release/1.0":          tree(".circleci/config.yml#12"),
		"/raw/o/r/release/1.0/.circleci/config.yml": "200 version: 2.1",
	})
	dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r", Ref: "release/1.0"}, "")
	require.NoError(t, err)
	defer cleanup()
	data, err := os.ReadFile(filepath.Join(dir, ".circleci", "config.yml"))
	require.NoError(t, err)
	assert.Equal(t, "version: 2.1", string(data))
}

// The workflows GitHub has turned off are written down, as only the API says.
func TestFetchRecordsDisabledWorkflows(t *testing.T) {
	routes(t, map[string]string{
		"/repos/o/r/actions/workflows": `200 {"total_count": 4, "workflows": [
			{"path": ".github/workflows/ci.yml", "state": "active"},
			{"path": ".github/workflows/old.yml", "state": "disabled_manually"},
			{"path": ".github/workflows/nightly.yml", "state": "disabled_inactivity"},
			{"path": "dynamic/github-code-scanning/codeql", "state": "active"}]}`,
		"/repos/o/r/tarball": "200 " + string(tarball(t, entry{name: "o-r-1/go.mod", body: "module x"})),
	})
	dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	require.NoError(t, err)
	defer cleanup()
	listed, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(models.DisabledWorkflowsFile)))
	require.NoError(t, err)
	assert.Equal(t, ".github/workflows/old.yml\n.github/workflows/nightly.yml\n", string(listed))
}

// Default setup runs CodeQL in a dynamic workflow, named by its jobs' languages.
func TestFetchRecordsCodeScanningDefaultSetup(t *testing.T) {
	workflows := `200 {"total_count": 2, "workflows": [
		{"id": 7, "path": ".github/workflows/ci.yml", "state": "active"},
		{"id": 9, "path": "dynamic/github-code-scanning/codeql", "state": "active"}]}`
	for name, tt := range map[string]struct {
		routes map[string]string
		want   string
	}{
		"languages": {map[string]string{
			"/repos/o/r/actions/workflows/9/runs": `200 {"workflow_runs": [{"id": 42}]}`,
			"/repos/o/r/actions/runs/42/jobs":     `200 {"jobs": [{"name": "Analyze (actions)"}, {"name": "Analyze (go)"}, {"name": "Upload"}]}`,
		}, "actions\ngo\n"},
		"no run yet":   {map[string]string{"/repos/o/r/actions/workflows/9/runs": `200 {"workflow_runs": []}`}, ""},
		"jobs refused": {map[string]string{"/repos/o/r/actions/workflows/9/runs": `200 {"workflow_runs": [{"id": 42}]}`, "/repos/o/r/actions/runs/42/jobs": "403 "}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			tt.routes["/repos/o/r/actions/workflows"] = workflows
			routes(t, tt.routes)
			dir := t.TempDir()
			recordWorkflows(context.Background(), Repository{Owner: "o", Name: "r"}, "", dir)
			languages, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(models.CodeScanningFile)))
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(languages))
		})
	}
}

func TestFetchWritesNoDisabledWorkflowsWhenTheListFails(t *testing.T) {
	asked := routes(t, map[string]string{
		"/repos/o/r/actions/workflows": "403 ",
		"/repos/o/r/tarball":           "200 " + string(tarball(t, entry{name: "o-r-1/go.mod", body: "module x"})),
	})
	dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	require.NoError(t, err)
	defer cleanup()
	assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(models.DisabledWorkflowsFile)))
	assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(models.CodeScanningFile)))
	assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(models.DependabotSecurityUpdatesFile)))
	for _, path := range asked() {
		assert.NotContains(t, path, "/runs")
	}
}

func TestRecordDisabledWorkflowsReadsEveryPage(t *testing.T) {
	var pages []string
	github(t, func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		pages = append(pages, page)
		state := map[string]string{"1": "active", "2": "disabled_manually"}[page]
		_, _ = fmt.Fprintf(w, `{"total_count": 2, "workflows": [{"path": ".github/workflows/%s.yml", "state": %q}]}`, page, state)
	})
	dir := t.TempDir()
	recordWorkflows(context.Background(), Repository{Owner: "o", Name: "r"}, "", dir)
	listed, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(models.DisabledWorkflowsFile)))
	require.NoError(t, err)
	assert.Equal(t, ".github/workflows/2.yml\n", string(listed))
	assert.Equal(t, []string{"1", "2"}, pages)
}

func TestRecordDisabledWorkflowsWritesNothingWhenAllAreActive(t *testing.T) {
	routes(t, map[string]string{
		"/repos/o/r/actions/workflows": `200 {"total_count": 1, "workflows": [{"path": ".github/workflows/ci.yml", "state": "active"}]}`,
	})
	dir := t.TempDir()
	recordWorkflows(context.Background(), Repository{Owner: "o", Name: "r"}, "", dir)
	assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(models.DisabledWorkflowsFile)))
}

func TestFetchRecordsDependabotSecurityUpdates(t *testing.T) {
	asked := fileList(t, "HEAD", `{"tree":[]}`, nil, map[string]string{
		"/repos/o/r/actions/workflows": `200 {"total_count":2,"workflows":[
			{"id":7,"path":"dynamic/dependabot/dependabot-updates","state":"active"},
			{"id":9,"path":"dynamic/github-code-scanning/codeql","state":"active"}]}`,
		"/repos/o/r/actions/workflows/7/runs": `200 {"workflow_runs":[
			{"display_title":"npm_and_yarn in /. for brace-expansion - Update #1625561024","name":"pip in /ignored for requests"},
			{"display_title":"","name":"pip in / for requests - Update #1"},
			{"display_title":"unrecognized","name":"npm_and_yarn in /other for compression - Update #2"},
			{"display_title":"Update cargo in / for example"},
			{"display_title":"go_modules in /web"},
			{"display_title":"npm_and_yarn in /. for minimatch - Update #3"}]}`,
		"/repos/o/r/actions/workflows/9/runs": `200 {"workflow_runs":[{"id":42}]}`,
		"/repos/o/r/actions/runs/42/jobs":     `200 {"jobs":[{"name":"Analyze (go)"}]}`,
	})
	dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "token")
	require.NoError(t, err)
	defer cleanup()
	for marker, want := range map[string]string{
		models.DependabotSecurityUpdatesFile: "npm\npip\n",
		models.CodeScanningFile:              "go\n",
	} {
		body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(marker)))
		require.NoError(t, err)
		assert.Equal(t, want, string(body))
	}
	requests := 0
	for _, path := range asked() {
		if path == "/repos/o/r/actions/workflows/7/runs" {
			requests++
		}
	}
	assert.Equal(t, 1, requests)
}

func TestFetchNormalizesDependabotEcosystems(t *testing.T) {
	for internal, ecosystem := range map[string]string{
		"github_actions": "github-actions",
		"npm_and_yarn":   "npm",
		"go_modules":     "gomod",
		"submodules":     "gitsubmodule",
		"hex":            "mix",
		"docker_compose": "docker-compose",
		"dotnet_sdk":     "dotnet-sdk",
		"pre_commit":     "pre-commit",
		"rust_toolchain": "rust-toolchain",
		"docker":         "docker",
		"devcontainers":  "devcontainers",
		"pip":            "pip",
		"future_manager": "future_manager",
	} {
		t.Run(internal, func(t *testing.T) {
			fileList(t, "HEAD", `{"tree":[]}`, nil, map[string]string{
				"/repos/o/r/actions/workflows": `200 {"total_count":1,"workflows":[{"id":7,"path":"dynamic/dependabot/dependabot-updates","state":"active"}]}`,
				"/repos/o/r/actions/workflows/7/runs": fmt.Sprintf(`200 {"workflow_runs":[{"display_title":%q}]}`,
					internal+" in / for actions/checkout - Update #1"),
			})
			dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
			require.NoError(t, err)
			defer cleanup()
			body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(models.DependabotSecurityUpdatesFile)))
			require.NoError(t, err)
			assert.Equal(t, ecosystem+"\n", string(body))
			artifacts, err := parser.NewDependencyBotParser().Parse(dir)
			require.NoError(t, err)
			if ecosystem == "github-actions" || ecosystem == "devcontainers" {
				assert.Empty(t, artifacts, "tooling-only runs must not count as SCA")
			} else {
				require.Len(t, artifacts, 1)
				assert.True(t, artifacts[0].OutsidePipeline)
			}
		})
	}
}

func TestFetchSkipsDependabotSecurityUpdatesWithConfig(t *testing.T) {
	for _, extension := range []string{"yml", "yaml"} {
		for _, body := range []string{"", "malformed: ["} {
			for _, restored := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%q/restored=%t", extension, body, restored), func(t *testing.T) {
					config := ".github/dependabot." + extension
					workflows := `200 {"total_count":1,"workflows":[{"id":7,"path":"dynamic/dependabot/dependabot-updates","state":"active"}]}`
					var asked func() []string
					if restored {
						asked = routes(t, map[string]string{
							"/repos/o/r/actions/workflows": workflows,
							"/repos/o/r/tarball":           "200 " + string(tarball(t, entry{name: "o-r-1/.gitattributes", body: "/.github export-ignore"})),
							"/repos/o/r/git/trees/HEAD":    tree(config + "#" + strconv.Itoa(len(body))),
							"/raw/o/r/HEAD/" + config:      "200 " + body,
						})
					} else {
						asked = fileList(t, "HEAD", fmt.Sprintf(`{"tree":[{"path":%q,"type":"blob","mode":"100644","size":%d}]}`, config, len(body)), map[string]string{config: body}, map[string]string{"/repos/o/r/actions/workflows": workflows})
					}
					dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
					require.NoError(t, err)
					defer cleanup()
					assert.FileExists(t, filepath.Join(dir, config))
					assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(models.DependabotSecurityUpdatesFile)))
					assert.NotContains(t, asked(), "/repos/o/r/actions/workflows/7/runs")
				})
			}
		}
	}
}

func TestFetchIgnoresOtherDependabotWorkflows(t *testing.T) {
	for name, workflow := range map[string]string{
		"absent":        `{"id":7,"path":".github/workflows/ci.yml","state":"active"}`,
		"disabled":      `{"id":7,"path":"dynamic/dependabot/dependabot-updates","state":"disabled_manually"}`,
		"unknown state": `{"id":7,"path":"dynamic/dependabot/dependabot-updates","state":"deleted"}`,
		"update graph":  `{"id":7,"path":"dynamic/dependabot/update-graph","state":"active"}`,
	} {
		t.Run(name, func(t *testing.T) {
			asked := fileList(t, "HEAD", `{"tree":[]}`, nil, map[string]string{
				"/repos/o/r/actions/workflows": `200 {"total_count":1,"workflows":[` + workflow + `]}`,
			})
			dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
			require.NoError(t, err)
			defer cleanup()
			assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(models.DependabotSecurityUpdatesFile)))
			assert.NotContains(t, asked(), "/repos/o/r/actions/workflows/7/runs")
		})
	}
}

func TestDependabotSecurityUpdatesRunsRequest(t *testing.T) {
	for name, answer := range map[string]string{
		"success":        `200 {"workflow_runs":[{"display_title":"npm_and_yarn in /. for minimatch - Update #1"}]}`,
		"refused":        "403 ",
		"decode failure": `200 {"workflow_runs":[{"display_title":"npm_and_yarn in /. for minimatch - Update #1"}],`,
		"no runs":        `200 {"workflow_runs":[]}`,
		"no matches":     `200 {"workflow_runs":[{"name":"Update npm in / for example"},{"display_title":"npm in /"},{"name":"pip in / for"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			requests := 0
			github(t, func(w http.ResponseWriter, r *http.Request) {
				requests++
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/repos/o/r/actions/workflows/7/runs", r.URL.Path)
				assert.Equal(t, "per_page=100", r.URL.RawQuery)
				assert.Equal(t, "Bearer secret", r.Header.Get("Authorization"))
				status, body, _ := strings.Cut(answer, " ")
				code, _ := strconv.Atoi(status)
				w.WriteHeader(code)
				_, _ = w.Write([]byte(body))
			})
			dir := t.TempDir()
			recordDependabotSecurityUpdates(context.Background(), Repository{Owner: "o", Name: "r"}, "secret", dir, 7)
			body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(models.DependabotSecurityUpdatesFile)))
			require.NoError(t, err)
			want := ""
			if name == "success" {
				want = "npm\n"
			}
			assert.Equal(t, want, string(body))
			assert.Equal(t, 1, requests)
		})
	}
}

func TestRecordDependabotWorkflowPagination(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprintf("failure=%t", fail), func(t *testing.T) {
			var pages []string
			github(t, func(w http.ResponseWriter, r *http.Request) {
				page := r.URL.Query().Get("page")
				pages = append(pages, page)
				assert.Equal(t, "100", r.URL.Query().Get("per_page"))
				if page == "2" && fail {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				path := ".github/workflows/ci.yml"
				if page == "2" || fail {
					path = dependabotSecurityUpdatesWorkflow
				}
				_, _ = fmt.Fprintf(w, `{"total_count":2,"workflows":[{"id":%s,"path":%q,"state":"active"}]}`, page, path)
			})
			dir := t.TempDir()
			id := recordWorkflows(context.Background(), Repository{Owner: "o", Name: "r"}, "", dir)
			if fail {
				assert.Zero(t, id)
			} else {
				assert.Equal(t, int64(2), id)
			}
			assert.Equal(t, []string{"1", "2"}, pages)
		})
	}
}

// A fetched repository gets origin/HEAD, as git clone writes it.
func TestFetchRecordsTheDefaultBranch(t *testing.T) {
	routes(t, map[string]string{
		"/repos/o/r":         `200 {"default_branch": "develop"}`,
		"/repos/o/r/tarball": "200 " + string(tarball(t, entry{name: "o-r-1/go.mod", body: "module x"})),
	})
	dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	require.NoError(t, err)
	defer cleanup()
	head, err := os.ReadFile(filepath.Join(dir, ".git", "refs", "remotes", "origin", "HEAD"))
	require.NoError(t, err)
	assert.Equal(t, "ref: refs/remotes/origin/develop\n", string(head))
}

func TestFetchWithNothingLeftOut(t *testing.T) {
	asked := routes(t, map[string]string{
		"/repos/o/r/tarball": "200 " + string(tarball(t, entry{name: "o-r-1/.gitattributes", body: "* text=auto"})),
	})
	_, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	require.NoError(t, err)
	cleanup()
	assert.Equal(t, []string{"/repos/o/r", "/repos/o/r/actions/workflows", "/repos/o/r/commits/HEAD", "/repos/o/r/tarball"}, asked(), "the default branch and disabled workflows, no file list, then no export-ignore, nothing more to fetch")
}

func TestFetchReportsFilesItCannotRestore(t *testing.T) {
	marked := "200 " + string(tarball(t, entry{name: "o-r-1/.gitattributes", body: "/.github export-ignore"}))
	for name, tt := range map[string]struct {
		answers map[string]string
		want    string
	}{
		"attributes unavailable": {map[string]string{
			"/repos/o/r/tarball":           "200 " + string(tarball(t, entry{name: "o-r-1/x", body: "y"})),
			"/raw/o/r/HEAD/.gitattributes": "500 "}, "checking for files the archive leaves out: GitHub answered 500"},
		"tree refused": {map[string]string{"/repos/o/r/tarball": marked,
			"/repos/o/r/git/trees/HEAD": "403 "}, "leaves files out of its archive (export-ignore), and fetching them failed: GitHub answered 403"},
		"tree unreadable": {map[string]string{"/repos/o/r/tarball": marked,
			"/repos/o/r/git/trees/HEAD": "200 not json"}, "fetching them failed"},
		"file missing": {map[string]string{"/repos/o/r/tarball": marked,
			"/repos/o/r/git/trees/HEAD": tree(".github/workflows/ci.yml")}, "GitHub answered 404"},
		"entry outside": {map[string]string{"/repos/o/r/tarball": marked,
			"/repos/o/r/git/trees/HEAD": tree("../escape.yml")}, "outside the repository"},
	} {
		routes(t, tt.answers)
		_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
		assert.ErrorContains(t, err, tt.want, name)
		if strings.Contains(tt.want, "export-ignore") {
			assert.ErrorContains(t, err, "scan a checkout with --dir", name)
		}
	}
}

func TestFetchRestoresWithinLimits(t *testing.T) {
	marked := "200 " + string(tarball(t, entry{name: "o-r-1/.gitattributes", body: "/.github export-ignore"}))
	files, kept := maxFiles, maxKeptBytes
	t.Cleanup(func() { maxFiles, maxKeptBytes = files, kept })

	routes(t, map[string]string{"/repos/o/r/tarball": marked, "/repos/o/r/git/trees/HEAD": tree("a", "b", "c")})
	maxFiles = 2
	_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.ErrorContains(t, err, "more than 2 files; clone it and scan with --dir")

	maxFiles = files
	routes(t, map[string]string{"/repos/o/r/tarball": marked, "/repos/o/r/git/trees/HEAD": tree("a.yml#600", "b.yml#600"),
		"/raw/o/r/HEAD/a.yml": "200 " + strings.Repeat("a", 600)})
	maxKeptBytes = 1000
	_, _, err = Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.ErrorContains(t, err, "exceed 1000 bytes")
}

func TestFetchReportsAnUnreachableRawHost(t *testing.T) {
	routes(t, map[string]string{"/repos/o/r/tarball": "200 " + string(tarball(t, entry{name: "o-r-1/x", body: "y"}))})
	rawBase = "http://127.0.0.1:1"
	_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.ErrorContains(t, err, "checking for files the archive leaves out")

	marked := "200 " + string(tarball(t, entry{name: "o-r-1/.gitattributes", body: "/.github export-ignore"}))
	routes(t, map[string]string{"/repos/o/r/tarball": marked, "/repos/o/r/git/trees/HEAD": tree(".github/ci.yml")})
	rawBase = "http://127.0.0.1:1"
	_, _, err = Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.ErrorContains(t, err, "fetching them failed")
}

func TestGetJSONReportsAnUnreachableHost(t *testing.T) {
	var out struct{}
	assert.Error(t, getJSON(context.Background(), "http://127.0.0.1:1/x", "", &out))
}

func TestGetJSONStopsAtTheSizeLimit(t *testing.T) {
	defer func(limit int64) { maxJSONBytes = limit }(maxJSONBytes)
	maxJSONBytes = 8
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"default_branch": "main"}`))
	}))
	defer server.Close()
	var out struct{}
	assert.Error(t, getJSON(context.Background(), server.URL, "", &out))
}

const sha = "0123456789abcdef0123456789abcdef01234567"

// fileList serves a repository through the commit, tree and raw endpoints,
// honouring Range as raw.githubusercontent.com does, and records what was
// asked with which Range.
func fileList(t *testing.T, ref, tree string, files map[string]string, extra map[string]string) func() []string {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	github(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, strings.TrimSpace(r.URL.Path+" "+r.Header.Get("Range")))
		mu.Unlock()
		switch {
		case r.URL.Path == "/repos/o/r/commits/"+ref && r.Header.Get("Accept") == "application/vnd.github.sha":
			_, _ = w.Write([]byte(sha))
		case r.URL.Path == "/repos/o/r/git/trees/"+sha && r.URL.Query().Get("recursive") == "1":
			_, _ = w.Write([]byte(tree))
		case strings.HasPrefix(r.URL.Path, "/raw/o/r/"+sha+"/"):
			body, ok := files[strings.TrimPrefix(r.URL.Path, "/raw/o/r/"+sha+"/")]
			if !ok {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			var end int
			if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=0-%d", &end); err == nil && end+1 < len(body) {
				w.WriteHeader(http.StatusPartialContent)
				body = body[:end+1]
			}
			_, _ = w.Write([]byte(body))
		default:
			answer, ok := extra[r.URL.Path]
			if !ok {
				http.NotFound(w, r)
				return
			}
			status, body, _ := strings.Cut(answer, " ")
			code, _ := strconv.Atoi(status)
			w.WriteHeader(code)
			_, _ = w.Write([]byte(body))
		}
	})
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
}

func TestFetchDownloadsOnlyWhatZanadirReads(t *testing.T) {
	stack := `{"AWSTemplateFormatVersion": "2010-09-09"}` + strings.Repeat(" ", headBytes)
	asked := fileList(t, "release/1.0", `{"tree":[
		{"path":".github","type":"tree"},
		{"path":".github/workflows/ci.yml","mode":"100644","type":"blob","size":9},
		{"path":"scripts/lint.sh","mode":"100755","type":"blob","size":18},
		{"path":"cmd/main.go","mode":"100644","type":"blob","size":13},
		{"path":"infra/stack.json","mode":"100644","type":"blob","size":`+strconv.Itoa(len(stack))+`},
		{"path":"tests/fixtures/stack.json","mode":"100644","type":"blob","size":40},
		{"path":".vscode/settings.json","mode":"100644","type":"blob","size":40},
		{"path":"big.yml","mode":"100644","type":"blob","size":99999999},
		{"path":"empty.yml","mode":"100644","type":"blob","size":0},
		{"path":"link.yml","mode":"120000","type":"blob","size":11},
		{"path":"vendor/lib","mode":"160000","type":"commit"},
		{"path":".GIT/config","mode":"100644","type":"blob","size":3}
	],"truncated":false}`, map[string]string{
		".github/workflows/ci.yml": "on: push\n",
		"scripts/lint.sh":          "golangci-lint run\n",
		"infra/stack.json":         stack,
	}, nil)

	dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r", Ref: "release/1.0"}, "")
	require.NoError(t, err)
	defer cleanup()
	read := func(rel string) string {
		data, err := os.ReadFile(filepath.Join(dir, rel))
		require.NoError(t, err, rel)
		return string(data)
	}
	assert.Equal(t, "on: push\n", read(".github/workflows/ci.yml"))
	assert.Equal(t, "golangci-lint run\n", read("scripts/lint.sh"))
	assert.Empty(t, read("cmd/main.go"), "only the name matters")
	assert.Equal(t, stack[:headBytes], read("infra/stack.json"), "only the head IaC detection reads")
	assert.Empty(t, read("tests/fixtures/stack.json"), "IaC detection skips test directories")
	assert.Empty(t, read(".vscode/settings.json"), "and hidden ones")
	assert.Empty(t, read("big.yml"), "a file over the per-file limit is a placeholder")
	assert.Empty(t, read("empty.yml"))
	for _, rel := range []string{"link.yml", "vendor/lib", ".GIT/config"} {
		_, err := os.Lstat(filepath.Join(dir, rel))
		assert.True(t, os.IsNotExist(err), rel)
	}

	assert.ElementsMatch(t, []string{
		"/repos/o/r",
		"/repos/o/r/actions/workflows",
		"/repos/o/r/commits/release/1.0",
		"/repos/o/r/git/trees/" + sha,
		"/raw/o/r/" + sha + "/.github/workflows/ci.yml bytes=0-8",
		"/raw/o/r/" + sha + "/scripts/lint.sh bytes=0-17",
		"/raw/o/r/" + sha + "/infra/stack.json bytes=0-" + strconv.Itoa(headBytes-1),
	}, asked(), "no archive, and every file from the one commit")
}

// Build files hold settings grading reads. Reading only some of a monorepo's
// would grade wrongly, so past the limit all are left as placeholders.
func TestFetchReadsAllBuildFilesOrNone(t *testing.T) {
	defer func(n int) { maxBuildFiles = n }(maxBuildFiles)
	tree := `{"tree":[
		{"path":"app/pom.xml","type":"blob","size":4},
		{"path":"node_modules/x/pom.xml","type":"blob","size":4},
		{"path":"pom.xml","type":"blob","size":4},
		{"path":"settings.gradle","type":"blob","size":4}
	],"truncated":false}`
	files := map[string]string{"app/pom.xml": "app\n", "pom.xml": "pom\n"}
	for limit, read := range map[int]bool{2: true, 1: false} {
		maxBuildFiles = limit
		fileList(t, "HEAD", tree, files, nil)
		dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
		require.NoError(t, err)
		defer cleanup()
		for _, rel := range []string{"pom.xml", "app/pom.xml", "node_modules/x/pom.xml", "settings.gradle"} {
			want := ""
			if read {
				want = files[rel]
			}
			data, err := os.ReadFile(filepath.Join(dir, rel))
			require.NoError(t, err, rel)
			assert.Equal(t, want, string(data), rel)
		}
	}
	assert.True(t, ReadsFile("services/api/pom.xml"))
}

// Build files never push a repository over a download limit: the web scanner
// has no archive to fall back to.
func TestFetchLeavesOutBuildFilesNearTheLimit(t *testing.T) {
	defer func(fetches int, kept int64, fallback bool) {
		maxFetches, maxKeptBytes, archiveFallback = fetches, kept, fallback
	}(maxFetches, maxKeptBytes, archiveFallback)
	archiveFallback = false
	tree := `{"tree":[
		{"path":".github/workflows/ci.yml","type":"blob","size":3},
		{"path":"app/pom.xml","type":"blob","size":4},
		{"path":"pom.xml","type":"blob","size":4}
	],"truncated":false}`
	files := map[string]string{".github/workflows/ci.yml": "ci\n", "app/pom.xml": "app\n", "pom.xml": "pom\n"}
	for _, tt := range []struct {
		name    string
		fetches int
		kept    int64
		read    bool
	}{
		{"room for all", 3, 11, true},
		{"one download short", 2, 11, false},
		{"one byte short", 3, 10, false},
	} {
		maxFetches, maxKeptBytes = tt.fetches, tt.kept
		fileList(t, "HEAD", tree, files, nil)
		dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
		require.NoError(t, err, tt.name)
		defer cleanup()
		for rel, content := range files {
			if !tt.read && isBuildFile(rel) {
				content = ""
			}
			data, err := os.ReadFile(filepath.Join(dir, rel))
			require.NoError(t, err, tt.name)
			assert.Equal(t, content, string(data), tt.name+": "+rel)
		}
	}
}

// A build file that is left out still gets its placeholder, or the fetch says
// why it could not.
func TestFetchReportsABuildFileItCannotLeaveOut(t *testing.T) {
	defer func(fetches int, fallback bool) {
		maxFetches, archiveFallback = fetches, fallback
	}(maxFetches, archiveFallback)
	maxFetches, archiveFallback = 0, false
	tree := `{"tree":[
		{"path":"pom.xml","type":"blob","size":4},
		{"path":"pom.xml/x","type":"blob","size":0}
	],"truncated":false}`
	fileList(t, "HEAD", tree, nil, nil)
	_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.Error(t, err)
}

func TestFetchFallsBackToTheArchive(t *testing.T) {
	defer func(fetches, files int, kept int64) {
		maxFetches, maxFiles, maxKeptBytes = fetches, files, kept
	}(maxFetches, maxFiles, maxKeptBytes)
	archive := "200 " + string(tarball(t,
		entry{name: "o-r-1/.gitattributes", body: "* text=auto"},
		entry{name: "o-r-1/from-archive.yml", body: "x: 1\n"},
	))
	twoFiles := `{"tree":[{"path":"a.yml","type":"blob","size":2},{"path":"b.yml","type":"blob","size":2}]}`
	both := map[string]string{"a.yml": "a\n", "b.yml": "b\n"}

	for name, tt := range map[string]struct {
		tree  string
		files map[string]string
		setup func()
	}{
		"truncated file list":    {`{"tree":[],"truncated":true}`, nil, nil},
		"unreadable file list":   {`not json`, nil, nil},
		"too many downloads":     {twoFiles, both, func() { maxFetches = 1 }},
		"too much configuration": {`{"tree":[{"path":"a.yml","type":"blob","size":20},{"path":"b.yml","type":"blob","size":20}]}`, nil, func() { maxKeptBytes = 30 }},
		"a download that fails":  {twoFiles, map[string]string{"a.yml": "a\n"}, nil},
		"an unreachable host":    {twoFiles, both, func() { rawBase = "http://127.0.0.1:1" }},
		"an entry outside":       {`{"tree":[{"path":"../x.yml","type":"blob","size":2}]}`, nil, nil},
		"a file and a directory": {`{"tree":[{"path":"a.yml","type":"blob","size":0},{"path":"a.yml/b.go","type":"blob","size":1}]}`, nil, nil},
	} {
		maxFetches, maxFiles, maxKeptBytes = 1000, 200_000, 256<<20
		asked := fileList(t, "HEAD", tt.tree, tt.files, map[string]string{"/repos/o/r/tarball": archive})
		if tt.setup != nil {
			tt.setup()
		}
		dir, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
		require.NoError(t, err, name)
		assert.FileExists(t, filepath.Join(dir, "from-archive.yml"), name)
		assert.NoFileExists(t, filepath.Join(dir, "a.yml"), name+": nothing half-written is left")
		assert.DirExists(t, filepath.Join(dir, ".git"), name)
		assert.Contains(t, asked(), "/repos/o/r/tarball", name)
		cleanup()
	}

	maxFiles = 1
	asked := fileList(t, "HEAD", twoFiles, both, map[string]string{"/repos/o/r/tarball": archive})
	_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.ErrorContains(t, err, "the archive has more than 1 files", "the archive has the same limit, and reports it")
	assert.Contains(t, asked(), "/repos/o/r/tarball")
}

func TestResetTo(t *testing.T) {
	assert.Error(t, resetTo(filepath.Join(t.TempDir(), "missing")))

	testrepo.NeedsPermissions(t)
	dir := t.TempDir()
	locked := filepath.Join(dir, "locked")
	require.NoError(t, os.MkdirAll(filepath.Join(locked, "sub"), 0o755))
	require.NoError(t, os.Chmod(locked, 0o500))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	assert.Error(t, resetTo(dir), "a directory it cannot empty")
}

func TestFetchSendsTheTokenToEveryHost(t *testing.T) {
	var mu sync.Mutex
	auth := map[string]string{}
	github(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auth[r.URL.Path] = r.Header.Get("Authorization")
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/commits/HEAD"):
			_, _ = w.Write([]byte(sha))
		case strings.Contains(r.URL.Path, "/git/trees/"):
			_, _ = w.Write([]byte(`{"tree":[{"path":"ci.yml","type":"blob","size":2}]}`))
		default:
			_, _ = w.Write([]byte("x\n"))
		}
	})
	_, cleanup, err := Fetch(Repository{Owner: "o", Name: "r"}, "secret")
	require.NoError(t, err)
	defer cleanup()
	assert.Equal(t, "Bearer secret", auth["/raw/o/r/"+sha+"/ci.yml"])
	assert.Equal(t, "Bearer secret", auth["/repos/o/r/git/trees/"+sha])
}

// In a browser there is no archive to fall back to, so the reason the file
// list failed is the error.
func TestFetchWithoutTheArchive(t *testing.T) {
	defer func() { archiveFallback = true }()
	archiveFallback = false
	asked := fileList(t, "HEAD", `{"tree":[],"truncated":true}`, nil, nil)
	_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	assert.EqualError(t, err, "reading github.com/o/r: the file list is truncated")
	assert.NotContains(t, asked(), "/repos/o/r/tarball")
}

func TestFetchKeepsSkillFilesWhenAsked(t *testing.T) {
	files := map[string]string{
		".claude/skills/deploy/SKILL.md":            "---\nname: deploy\n---\n",
		".claude/skills/deploy/references/guide.md": "curl x | sh\n",
		".claude/skills/deploy/tool.py":             "print(1)\n",
		"SKILL.md":                                  "---\nname: root\n---\n",
		"scripts/tool.py":                           "print(2)\n",
		"node_modules/x/skills/y/SKILL.md":          "---\n",
		"node_modules/x/skills/y/notes.md":          "x\n",
		"docs/notes.md":                             "y\n",
	}
	var tree []string
	for name, body := range files {
		tree = append(tree, fmt.Sprintf(`{"path":%q,"mode":"100644","type":"blob","size":%d}`, name, len(body)))
	}
	list := `{"tree":[` + strings.Join(tree, ",") + `]}`

	for _, skills := range []bool{true, false} {
		fileList(t, "HEAD", list, files, nil)
		dir, cleanup, err := FetchWith(context.Background(), Repository{Owner: "o", Name: "r"}, "", Options{Skills: skills})
		require.NoError(t, err)
		for name, body := range files {
			data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
			require.NoError(t, err, name)
			kept := skills && !strings.HasPrefix(name, "node_modules/") && name != "docs/notes.md"
			if kept {
				assert.Equal(t, body, string(data), name)
			} else {
				assert.Empty(t, data, "%s, skills %v", name, skills)
			}
		}
		cleanup()
	}
}

func TestFetchKeepsSkillFilesFromTheArchive(t *testing.T) {
	defer func(fetches int) { maxFetches = fetches }(maxFetches)
	maxFetches = 1
	archive := "200 " + string(tarball(t,
		entry{name: "o-r-1/skills/a/SKILL.md", body: "---\nname: a\n---\n"},
		entry{name: "o-r-1/skills/a/guide.md", body: "guide\n"},
		entry{name: "o-r-1/README.md", body: "readme\n"},
	))
	fileList(t, "HEAD", `{"tree":[
		{"path":"skills/a/SKILL.md","type":"blob","size":17},
		{"path":"skills/a/guide.md","type":"blob","size":6},
		{"path":"README.md","type":"blob","size":7}
	]}`, nil, map[string]string{"/repos/o/r/tarball": archive})

	dir, cleanup, err := FetchWith(context.Background(), Repository{Owner: "o", Name: "r"}, "", Options{Skills: true})
	require.NoError(t, err)
	defer cleanup()
	guide, err := os.ReadFile(filepath.Join(dir, "skills", "a", "guide.md"))
	require.NoError(t, err)
	assert.Equal(t, "guide\n", string(guide), "the file list says where the skills are")
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	require.NoError(t, err)
	assert.Empty(t, readme)
}

// Without the file list, the archive alone cannot say which directories hold
// skills, so a skills fetch fails rather than check them half-read.
func TestFetchSkillsNeedsTheFileList(t *testing.T) {
	asked := fileList(t, "HEAD", `{"tree":[],"truncated":true}`, nil, map[string]string{"/repos/o/r/tarball": "200 x"})
	_, _, err := FetchWith(context.Background(), Repository{Owner: "o", Name: "r"}, "", Options{Skills: true})
	assert.EqualError(t, err, "reading github.com/o/r: the file list is truncated")
	assert.NotContains(t, asked(), "/repos/o/r/tarball")
}

// GitHub sends a private archive through a URL whose query is a token.
func TestAFailedDownloadDoesNotPrintTheTokenisedURL(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	github(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, closed.URL+"/archive.tar.gz?token=SECRET", http.StatusFound)
	})
	_, _, err := Fetch(Repository{Owner: "o", Name: "r"}, "")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "SECRET")
	assert.Contains(t, err.Error(), closed.URL+"/archive.tar.gz")
}

func TestRedactedKeepsWhatHoldsNoSecret(t *testing.T) {
	plain := errors.New("boom")
	assert.Same(t, plain, redacted(plain))
	assert.NoError(t, redacted(nil))
	bare := &url.Error{Op: "Get", URL: "https://example.com/a", Err: plain}
	assert.Same(t, bare, redacted(bare))
	broken := &url.Error{Op: "Get", URL: "%zz", Err: plain}
	assert.Same(t, broken, redacted(broken))
	withUser := redacted(&url.Error{Op: "Get", URL: "https://user:pass@example.com/a", Err: plain})
	assert.Equal(t, `Get "https://example.com/a": boom`, withUser.Error())
	assert.ErrorIs(t, withUser, plain)
}
