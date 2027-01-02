// Package wrapper follows the build tools a CI step calls into the commands
// they stand for, so a linter run by "make lint" is seen as a linter.
package wrapper

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MustacheCase/zanadir/internal/shell"
)

// Bounds no real build reaches, since one wrapper may call another.
const (
	maxDepth = 8
	maxLines = 2000
)

// Expander reads the build files of one repository, each once.
type Expander struct {
	root      string
	makefiles map[string]*makefile
	taskfiles map[string]*taskfile
	misefiles map[string]map[string]*miseTask
	toxfiles  map[string]map[string]map[string]string
	gomakes   map[string]*gomakeBuild
	packages  map[string]*nodePackage

	workspaceDirs map[string][]string

	seen     map[string]bool
	lines    []string
	dirs     []string
	followed []FollowedCommand
	depth    int
	// ignoring counts the wrappers, around what is being followed, that
	// discard a failure.
	ignoring int
	// discarded is set inside a call whose failure shell.DiscardedCommands
	// reports, so that an exit in what it runs is not read as failing the step.
	discarded bool
	// hooked counts the pre-commit hooks around what is being followed.
	hooked int
}

// FollowedCommand pairs a command replaced by expansion with the lines it
// produced, so callers can keep wrapper text for rules the expansion misses.
type FollowedCommand struct {
	Command   string
	Expansion []string
	// Dirs is the directory each line of Expansion runs in, relative to the
	// repository root. Nil when all run where Command does.
	Dirs []string
}

// HookMark starts a command a pre-commit hook runs. pre-commit fails a hook
// that changes a file, so a formatter that rewrites files fails there as if it
// checked them. A step that writes the assignment itself is graded as a hook
// too. As an assignment it is left out wherever a command's program is matched.
const HookMark = "ZANADIR_PRECOMMIT_HOOK=1 "

// New returns an Expander for the repository at root.
func New(root string) *Expander {
	return &Expander{
		root:      root,
		makefiles: map[string]*makefile{},
		taskfiles: map[string]*taskfile{},
		misefiles: map[string]map[string]*miseTask{},
		toxfiles:  map[string]map[string]map[string]string{},
		gomakes:   map[string]*gomakeBuild{},
		packages:  map[string]*nodePackage{},

		workspaceDirs: map[string][]string{},
	}
}

// Expand returns the commands that a script's make, task and tox calls stand
// for, one per line.
func (e *Expander) Expand(script string) string {
	return e.ExpandIn("", script)
}

// ExpandIn is Expand for a script that starts in dir, relative to the
// repository root. A dir outside the repository is read as the root.
func (e *Expander) ExpandIn(dir, script string) string {
	e.seen, e.lines, e.dirs, e.followed = map[string]bool{}, nil, nil, nil
	start, ok := e.within(e.root, dir)
	if !ok {
		start = e.root
	}
	e.script(start, script)
	return strings.Join(e.lines, "\n")
}

// Followed returns the commands of the last Expand that it replaced with the
// commands they stand for, as written in the script. Those commands are not
// tool runs in their own right: the expansion is what runs.
func (e *Expander) Followed() []FollowedCommand {
	followed := slices.Clone(e.followed)
	for i := range followed {
		followed[i].Expansion = slices.Clone(followed[i].Expansion)
	}
	return followed
}

func (e *Expander) script(dir, script string) {
	if e.depth >= maxDepth {
		return
	}
	e.depth++
	defer func() { e.depth-- }()
	swallowed := shell.SwallowedCommands(script)
	known := script
	if e.depth > 1 {
		// This may be one line of a longer script, which can still raise what
		// the line reads as a condition.
		known += "\nexit 1"
	}
	discards := shell.DiscardedCommands(known)
	vars := newScriptVars()
	commands, chained := shell.ChainedCommands(script)
	for i, command := range commands {
		vars.open(command)
		if vars.assign(command, chained[i]) {
			continue
		}
		words, ok := resolve(vars.expand(command))
		vars.write(command)
		if !ok || len(words) == 0 {
			continue
		}
		if filepath.Base(words[0]) == "cd" {
			if len(words) > 1 {
				if next, ok := e.within(dir, words[1]); ok {
					dir = next
				}
			}
			continue
		}
		before := len(e.lines)
		outer := e.discarded
		e.discarded = outer || discards(command) && !inCaller[words[0]]
		e.ignored(e.discarded || swallowed(command), func() { e.follow(dir, words) })
		e.discarded = outer
		if len(e.lines) > before {
			e.followed = append(e.followed, FollowedCommand{Command: command,
				Expansion: slices.Clone(e.lines[before:]), Dirs: e.elsewhere(dir, before)})
		}
	}
}

// inCaller are never read as discarded: source and . run a file in the calling
// shell, so an exit in it ends the caller before any || is read, and so does a
// plain exit in a batch file run with call.
var inCaller = map[string]bool{"source": true, ".": true, "call": true}

// follow expands one command that runs a build tool.
func (e *Expander) follow(dir string, words []string) {
	switch filepath.Base(words[0]) {
	case "make", "gmake":
		e.make(dir, words[1:])
	case "task":
		e.task(dir, words[1:])
	case "mise":
		e.mise(dir, words[1:])
	case "tox":
		e.tox(dir, words[1:])
	case "go":
		e.goRun(dir, words[1:])
	case "goreleaser":
		e.goreleaser(dir, words[1:])
	case "npm":
		e.npm(dir, words[1:])
	case "yarn":
		e.yarn(dir, words[1:])
	case "pnpm":
		e.pnpm(dir, words[1:])
	case "bun":
		e.bun(dir, words[1:])
	case "turbo":
		e.turbo(dir, words[1:])
	case "lerna":
		e.lerna(dir, words[1:])
	case "changeset":
		e.changeset(dir, words[1:])
	case "nx":
		e.nx(dir, words[1:])
	case "npm-run-all", "npm-run-all2", "run-s", "run-p":
		e.runAll(dir, words[1:])
	case "pre-commit", "prek":
		if len(words) > 1 && words[1] == "run" {
			e.precommit(dir, words[2:])
		}
	case "source", ".":
		if len(words) > 1 {
			e.shellFile(dir, words[1], true)
		}
	case "call":
		if len(words) > 1 {
			e.follow(dir, words[1:])
		}
	case "cmd", "cmd.exe":
		for i, word := range words {
			if strings.EqualFold(word, "/c") || strings.EqualFold(word, "/k") {
				e.script(dir, strings.Trim(strings.Join(words[i+1:], " "), `"`))
				return
			}
		}
	default:
		switch {
		case shells[filepath.Base(words[0])]:
			e.shellRun(dir, words[1:])
		case isScriptPath(words[0]):
			e.shellFile(dir, words[0], false)
		case isBatchPath(words[0]):
			e.batchFile(dir, words[0], words[1:])
		}
	}
}

// emit records a command a wrapper stands for and follows it in turn.
func (e *Expander) emit(dir, command string) {
	if command = strings.TrimSpace(command); command == "" || len(e.lines) >= maxLines {
		return
	}
	line := command
	if e.hooked > 0 {
		line = HookMark + line
	}
	switch {
	case e.discarded:
		line = shell.Discard(line)
	case e.ignoring > 0:
		line += " || true"
	}
	e.lines = append(e.lines, line)
	e.dirs = append(e.dirs, dir)
	e.script(dir, command)
}

// elsewhere is the directory of each line from first on, relative to the root,
// or nil when all of them run in dir.
func (e *Expander) elsewhere(dir string, first int) []string {
	if !slices.ContainsFunc(e.dirs[first:], func(d string) bool { return d != dir }) {
		return nil
	}
	var dirs []string
	for _, d := range e.dirs[first:] {
		// within has already kept every one of them under the root.
		rel, _ := filepath.Rel(e.root, d)
		dirs = append(dirs, filepath.ToSlash(rel))
	}
	return dirs
}

// ignored follows what do emits as a wrapper that discards its failure, so
// grading reads it as it reads "|| true".
func (e *Expander) ignored(ignore bool, do func()) {
	if ignore {
		e.ignoring++
		defer func() { e.ignoring-- }()
	}
	do()
}

// once reports whether key is new, so a target in a cycle is not followed
// forever. One followed in a discarded call is followed again outside it, where
// it may fail, but not the other way round.
func (e *Expander) once(key string) bool {
	if e.discarded && !e.seen[key] {
		key += " discarded"
	}
	if e.seen[key] {
		return false
	}
	e.seen[key] = true
	return true
}

// within resolves path against dir, refusing anything outside the repository.
func (e *Expander) within(dir, path string) (string, bool) {
	// A shell path starting with "/" is absolute; on Windows filepath.IsAbs
	// also wants a drive letter, and joining would keep "/etc" in the root.
	if !filepath.IsAbs(path) && !strings.HasPrefix(path, "/") {
		path = filepath.Join(dir, path)
	}
	rel, err := filepath.Rel(e.root, path)
	return path, err == nil && !strings.HasPrefix(rel, "..")
}

// runPrefixes start another program: "uv run tox" runs tox.
var runPrefixes = map[string]bool{"uv": true, "poetry": true, "pdm": true, "pipx": true, "rye": true}

func unwrap(words []string) []string {
	for len(words) > 0 && (words[0] == "if" || words[0] == "elif" || words[0] == "while" || words[0] == "until" || words[0] == "!") {
		words = words[1:]
	}
	words = shell.Unwrap(words)
	switch {
	case len(words) > 2 && runPrefixes[words[0]] && words[1] == "run":
		words = words[2:]
		for len(words) > 0 && strings.HasPrefix(words[0], "-") {
			words = words[1:]
		}
	case len(words) > 2 && strings.HasPrefix(words[0], "python") && words[1] == "-m":
		words = words[2:]
	case len(words) > 1 && (words[0] == "npx" || words[0] == "bunx" || words[0] == "corepack"):
		words = words[1:]
		for len(words) > 1 && strings.HasPrefix(words[0], "-") {
			words = words[1:]
		}
	case len(words) > 1 && words[0] == "uvx":
		// Only pre-commit is read through uvx: other tools keep their uvx command.
		if tool := shell.RunnerTool(words); len(tool) > 0 && strings.Split(tool[0], "@")[0] == "pre-commit" {
			words = append([]string{"pre-commit"}, tool[1:]...)
		}
	case len(words) > 2 && (words[0] == "pnpm" || words[0] == "yarn" || words[0] == "npm") && (words[1] == "exec" || words[1] == "dlx"):
		words = words[2:]
	}
	return words
}

// resolve returns the words of the commands a use may stand for. They are
// read only when every candidate reads the same, so a branch that runs a
// different command leaves the use unknown.
func resolve(candidates []string) ([]string, bool) {
	var words []string
	for i, c := range candidates {
		w := unwrap(shell.Words(c))
		if i == 0 {
			words = w
		} else if !slices.Equal(w, words) {
			return nil, false
		}
	}
	return words, true
}

// findFile returns the first of names in dir, compared exactly, so a
// case-insensitive filesystem cannot give one file two names.
func findFile(dir string, names []string) string {
	entries, _ := os.ReadDir(dir)
	for _, name := range names {
		if slices.ContainsFunc(entries, func(entry os.DirEntry) bool {
			return entry.Name() == name && entry.Type().IsRegular()
		}) {
			return name
		}
	}
	return ""
}
