// Package shell reads the commands of a CI step's script without running it.
package shell

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Commands splits a script into commands, dropping comments: they name tools
// without running them.
func Commands(script string) []string {
	commands, _ := ChainedCommands(script)
	return commands
}

// ChainedCommands returns Commands(script) and, for each, whether an && or ||
// before it decides whether it runs.
func ChainedCommands(script string) (commands []string, chained []bool) {
	parts, ends := splitAt(joinContinuations(script), true)
	after := ""
	for i, part := range parts {
		if command := strings.TrimSpace(part); command != "" {
			commands = append(commands, command)
			chained = append(chained, after == "&&" || after == "||")
			after = ends[i]
		}
	}
	return commands, chained
}

// A line goes on after a backslash, or PowerShell's backtick after a space.
var continuation = regexp.MustCompile("\\\\\n|[ \t]`\r?\n")

func joinContinuations(script string) string {
	return continuation.ReplaceAllString(script, " ")
}

var heredoc = regexp.MustCompile(`<<-?\s*['"]?([A-Za-z_][A-Za-z0-9_]*)['"]?`)

// split cuts text at its top-level separators - between commands, or with
// words set at whitespace - leaving quotes, $(...) and backticks whole. A #
// starting a word begins a comment that runs to the end of the line, and a
// heredoc's body is text, not commands.
func split(text string, commands bool) []string {
	parts, _ := splitAt(text, commands)
	return parts
}

func splitAt(text string, commands bool) (parts, ends []string) {
	var current strings.Builder
	cut := func(end string) {
		parts, ends = append(parts, current.String()), append(ends, end)
		current.Reset()
	}
	quote, depth := byte(0), 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		top := quote == 0 && depth == 0
		switch {
		case c == '\\' && quote != '\'' && i+1 < len(text):
			current.WriteByte(c)
			i++
			c = text[i]
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == '$' && i+1 < len(text) && text[i+1] == '(':
			depth++
		case c == ')' && depth > 0:
			depth--
		case top && c == '#' && (i == 0 || strings.ContainsRune(" \t\n;|&", rune(text[i-1]))):
			for i+1 < len(text) && text[i+1] != '\n' {
				i++
			}
			continue
		case top && commands && c == '\n':
			if body := heredoc.FindStringSubmatch(current.String()); body != nil {
				i = skipHeredoc(text, i, body[1])
			}
			cut("\n")
			continue
		case top && commands && (c == ';' || c == '|' || c == '&' && i+1 < len(text) && text[i+1] == '&'):
			end := string(c)
			if i+1 < len(text) && (text[i+1] == '|' || text[i+1] == '&') && c != ';' {
				i++
				end = text[i-1 : i+1]
			}
			cut(end)
			continue
		case top && !commands && (c == ' ' || c == '\t'):
			if current.Len() > 0 {
				cut(" ")
			}
			continue
		}
		current.WriteByte(c)
	}
	if current.Len() > 0 || commands {
		cut("")
	}
	return parts, ends
}

// Words returns a command's program and arguments, past VAR=value and the
// wrappers that run it.
func Words(command string) []string {
	return Unwrap(split(strings.TrimSpace(command), false))
}

// Assigns reports whether a command sets assignment, written as VAR=value,
// before its program rather than in an argument.
func Assigns(command, assignment string) bool {
	words := split(strings.TrimSpace(command), false)
	return slices.Contains(words[:leading(words)], assignment)
}

// assignment matches a right-hand side that only sets a variable: NAME=value,
// NAME+=value, and the array forms NAME=(a b) and NAME+=(a b).
var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\+?=`)

// onlyAssignment reports whether rhs, the text after an ||, only sets one
// variable. A failure recorded that way is still raised later, so the step is
// not swallowing it: `scan || failed=1` followed by `exit 1` fails the build.
func onlyAssignment(rhs string) bool {
	rest := strings.TrimSpace(rhs)
	if rest == "" || !assignment.MatchString(rest) {
		return false
	}
	value := rest[strings.Index(rest, "=")+1:]
	return !strings.ContainsAny(value, " \t") || strings.HasPrefix(value, "(")
}

// leading counts the sudo and VAR=value words before a command's program.
func leading(words []string) int {
	n := 0
	for n < len(words) && (words[n] == "sudo" || strings.Contains(words[n], "=")) {
		n++
	}
	return n
}

// Unwrap returns words from the program a command runs, past VAR=value and
// the wrappers that run it with their options and arguments. It returns
// nothing when a wrapper runs nothing, and words from that wrapper on when it
// has an option Unwrap doesn't know.
func Unwrap(words []string) []string {
	i, _ := program(words, false)
	return words[i:]
}

// A wrapper runs the command that follows it. flags take no value, valued
// options take the next word or an attached one (-oL, --user=x), describing
// options make it run nothing the step waits for, and positional is how many
// arguments of its own come before the command.
type wrapper struct {
	flags, valued, describing map[string]bool
	positional                int
	// numeric accepts nice's old -N form.
	numeric bool
}

// nohup is left out: it is almost always used with &, and a backgrounded
// command cannot fail the step.
var wrappers = map[string]wrapper{
	// -b runs the command in the background, like nohup.
	"sudo": {
		flags: set("-A", "--askpass", "-B", "--bell", "-E", "--preserve-env", "-H", "--set-home",
			"-i", "--login", "-k", "--reset-timestamp", "-n", "--non-interactive", "-P", "--preserve-groups",
			"-S", "--stdin", "-s", "--shell"),
		valued: set("-u", "--user", "-g", "--group", "-C", "--close-from", "-D", "--chdir", "-h", "--host",
			"-p", "--prompt", "-r", "--role", "-t", "--type", "-T", "--command-timeout", "-U", "--other-user"),
		describing: set("-b", "--background"),
	},
	"env": {
		flags:  set("-", "-i", "--ignore-environment", "-0", "--null", "-v", "--debug"),
		valued: set("-u", "--unset", "-C", "--chdir", "-S", "--split-string"),
	},
	"timeout": {
		flags:      set("--preserve-status", "--foreground", "-v", "--verbose"),
		valued:     set("-s", "--signal", "-k", "--kill-after"),
		positional: 1,
	},
	// The first argument is a mask, or with -c a CPU list.
	"taskset": {
		flags:      set("-a", "--all-tasks", "-c", "--cpu-list"),
		describing: set("-p", "--pid"),
		positional: 1,
	},
	"nice":    {valued: set("-n", "--adjustment"), numeric: true},
	"stdbuf":  {valued: set("-i", "--input", "-o", "--output", "-e", "--error")},
	"time":    {flags: set("-p", "--portability", "-v", "--verbose", "-a", "--append", "-q", "--quiet"), valued: set("-f", "--format", "-o", "--output")},
	"command": {flags: set("-p"), describing: set("-v", "-V")},
	"exec":    {flags: set("-c", "-l"), valued: set("-a")},
	"xvfb-run": {
		flags: set("-a", "--auto-servernum", "-l", "--listen-tcp"),
		valued: set("-e", "--error-file", "-f", "--auth-file", "-n", "--server-num", "-p", "--xauth-protocol",
			"-s", "--server-args", "-w", "--wait"),
	},
}

// adjustment reports nice's old -N and --N forms.
func adjustment(word string) bool {
	n := strings.TrimPrefix(word[1:], "-")
	return n != "" && strings.Trim(n, "0123456789") == ""
}

// skip returns the index past the wrapper's options and arguments that start
// at words[i], whether the wrapper runs a command and whether it knows each
// option.
func (w wrapper) skip(words []string, i int) (next int, runs, known bool) {
	for i < len(words) && strings.HasPrefix(words[i], "-") {
		word := words[i]
		i++
		if word == "--" {
			break
		}
		if w.numeric && adjustment(word) {
			continue
		}
		name, attached := word, false
		if k := strings.IndexByte(word, '='); strings.HasPrefix(word, "--") && k > 0 {
			name, attached = word[:k], true
		} else if !strings.HasPrefix(word, "--") && len(word) > 2 {
			name, attached = word[:2], true
		}
		switch {
		case w.describing[name]:
			return i, false, true
		case w.valued[name]:
			if !attached {
				i++
			}
		case w.flags[name] && (!attached || strings.HasPrefix(word, "--")):
		default:
			return i, true, false
		}
	}
	return min(i+w.positional, len(words)), true, true
}

// program returns the index in words of the program a command runs, past
// VAR=value and the wrappers that run it, and past if, while and ! when
// conditional is set. It is len(words) when the command runs nothing. ok is
// false when a wrapper has an option it doesn't know: the index is then that
// wrapper's, as a missed match is better than an argument taken for a program.
func program(words []string, conditional bool) (i int, ok bool) {
	for i < len(words) {
		word := words[i]
		if conditional && conditions[word] || strings.Contains(word, "=") {
			i++
			continue
		}
		w, wraps := wrappers[executable(word)]
		if !wraps {
			return i, true
		}
		next, runs, known := w.skip(words, i+1)
		switch {
		case !known:
			return i, false
		case !runs:
			return len(words), true
		}
		i = next
	}
	return len(words), true
}

// NormalizeCommand reduces the executable word, past the wrappers that run
// it, to its unquoted basename. For cargo, it removes a rustup toolchain
// selector and recognizes sub-commands run through cargo-hack. Other words
// retain their quoting; no shell expansion is done.
func NormalizeCommand(command string) string {
	words := split(strings.TrimSpace(command), false)
	if i, ok := program(words, true); ok && i < len(words) {
		words[i] = executable(words[i])
		if words[i] == "cargo" {
			words = slices.Delete(words, i+1, i+1+toolchainWords(words[i+1:]))
			if i+1 < len(words) && words[i+1] == "hack" {
				words = slices.Delete(words, i+1, i+1+cargoHackWords(words[i+1:]))
			}
		}
	}
	return strings.Join(words, " ")
}

// executable reduces word to its unquoted basename when that can name a
// tool, and returns it as it is otherwise.
func executable(word string) string {
	program := word
	if len(program) >= 2 && (program[0] == '\'' || program[0] == '"') && program[len(program)-1] == program[0] {
		program = program[1 : len(program)-1]
	}
	base := path.Base(program)
	// A dynamic basename or incomplete quoting cannot identify a tool.
	if program != "" && !strings.HasSuffix(program, "/") && !strings.ContainsAny(program, "`\"'") && !strings.ContainsAny(base, "$\\() \t\n") {
		return base
	}
	return word
}

// toolchainWords counts the words of a rustup toolchain selector at the start
// of words: "+nightly", or one holding workflow expressions such as
// "+${{ env.RUST }}-gnu", which split at their spaces. It returns 0 when an
// expression is left open.
func toolchainWords(words []string) int {
	if len(words) == 0 || len(words[0]) < 2 || words[0][0] != '+' {
		return 0
	}
	return expressionWords(words)
}

// expressionWords counts an argument that may contain a workflow expression
// split over multiple words. An unclosed expression returns 0.
func expressionWords(words []string) int {
	open := 0
	for n, word := range words {
		open += strings.Count(word, "${{") - strings.Count(word, "}}")
		if open <= 0 {
			return n + 1
		}
	}
	return 0
}

var cargoHackValueFlags = set("-p", "--package", "--exclude", "-m", "--manifest-path",
	"-F", "--features", "--skip", "--exclude-features", "--include-features", "--group-features",
	"--mutually-exclusive-features", "--at-least-one-of", "--depth", "--target", "--version-range",
	"--version-step", "--partition", "--log-group", "--color")

// cargoHackWords counts hack and its leading options up to the sub-command.
// Returning 0 preserves invocations that run nothing or are ambiguous.
func cargoHackWords(words []string) int {
	if slices.Contains(words, "--print-command-list") {
		return 0
	}
	for i := 1; i < len(words); {
		word := words[i]
		if word == "--" || selfDescribingFlags[word] || strings.HasPrefix(word, "${{") {
			return 0
		}
		if !strings.HasPrefix(word, "-") {
			return i
		}
		optionWords := expressionWords(words[i:])
		if optionWords == 0 {
			return 0
		}
		i += optionWords
		if cargoHackValueFlags[word] || word == "--optional-deps" && i < len(words) && !strings.HasPrefix(words[i], "-") {
			if i == len(words) || strings.HasPrefix(words[i], "-") {
				return 0
			}
			valueWords := expressionWords(words[i:])
			if valueWords == 0 {
				return 0
			}
			i += valueWords
		}
	}
	return 0
}

// passiveCommands handle or fetch a tool's files without running it: making
// a freshly built grype executable, or downloading its installer, scans
// nothing.
var passiveCommands = set("cat", "chmod", "chown", "cp", "curl", "echo", "file", "install", "ln", "ls",
	"mkdir", "mv", "printf", "readlink", "realpath", "rm", "stat", "tar", "touch", "type", "unzip", "wget", "which")

// A package manager installs a tool when one of its first two words says so:
// "pip install bandit", "uv tool install ruff", "go install …/gosec".
var (
	packageManagers = set("apk", "apt", "apt-get", "brew", "bun", "cargo", "choco", "composer", "conda", "dnf",
		"dotnet", "gem", "go", "mamba", "npm", "pip", "pip3", "pipx", "pnpm", "poetry", "scoop", "uv", "yarn", "yum")
	installing = set("add", "binstall", "ci", "download", "get", "i", "inject", "install", "require")
	// Asking a tool for its version or help runs no scan.
	selfDescribing = set("--help", "--version", "-V", "-h", "-version", "help", "version")
	// Through a package runner only the flags count: "pnpm changeset version" and
	// "npx lerna version" bump versions.
	selfDescribingFlags = set("--help", "--version", "-V", "-h", "-version")
	// Package runners that run the tool named after them ("npx eslint"). "run" is
	// never stripped after npm, pnpm or yarn: that runs a package.json script,
	// which is expanded and read on its own.
	runners = set("npx", "bunx", "pnpx", "uvx")
	// The verb a runner needs before the tool.
	runnerVerbs = map[string]map[string]bool{
		"bun": set("x"), "hatch": set("run"), "npm": set("exec"), "pdm": set("run"), "pipx": set("run"),
		"pnpm": set("exec", "dlx"), "poetry": set("run"), "uv": set("run"), "yarn": set("exec", "dlx"),
	}
	// Runners that take a bare tool name.
	bareRunners = set("pnpm", "yarn")
	// Runner flags that take the next word as their value ("npx -p eslint eslint").
	valueFlags = set("-p", "--package", "--from", "--with", "--python")
)

// RunnerTool returns the words after a leading package runner and the runner's
// own flags ("npx --yes eslint --version" gives "eslint --version"), or nil
// when words do not start with a runner.
func RunnerTool(words []string) []string {
	program, rest := filepath.Base(words[0]), words[1:]
	switch {
	case runners[program]:
	case program == "uv" && len(rest) > 1 && rest[0] == "tool" && rest[1] == "run":
		rest = rest[2:]
	case len(rest) > 0 && runnerVerbs[program][rest[0]]:
		rest = rest[1:]
	case bareRunners[program] && len(rest) > 0 && !strings.HasPrefix(rest[0], "-"):
	default:
		return nil
	}
	for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
		flag := rest[0]
		rest = rest[1:]
		// A runner flag given as "--flag value" takes the value too; "--flag=value" is one word.
		if valueFlags[flag] && len(rest) > 0 {
			rest = rest[1:]
		}
	}
	return rest
}

func set(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// Passive reports whether a command handles, installs or describes a tool
// rather than running it.
func Passive(words []string) bool {
	for len(words) > 0 && conditions[words[0]] {
		words = words[1:]
	}
	words = Unwrap(words)
	if len(words) == 0 || tests[words[0]] {
		return true
	}
	if len(words) > 2 && strings.HasPrefix(filepath.Base(words[0]), "python") && words[1] == "-m" {
		words = words[2:]
	}
	if tool := RunnerTool(words); len(tool) == 2 && selfDescribingFlags[tool[1]] {
		return true
	}
	program := filepath.Base(words[0])
	switch {
	case passiveCommands[program]:
		return true
	case len(words) == 2 && selfDescribing[words[1]]:
		return true
	case packageManagers[program]:
		return slices.ContainsFunc(words[1:min(3, len(words))], func(w string) bool { return installing[w] })
	}
	return false
}

var (
	// A failure handed to || is kept only if what follows fails again.
	reraise    = regexp.MustCompile(`\bexit\s+(?:[1-9]|"?\$(?:\?|\{?[A-Za-z_]))|\bfalse\b|\breturn\s+[1-9]`)
	conditions = set("if", "elif", "while", "until", "!")
	tests      = set("[", "[[", "test")
)

// unquoted reports, for each byte of line, whether it sits outside quotes,
// backticks and backslash escapes, the way split reads them, so a ; or ||
// inside bash -c '...' belongs to the quoted script, not to the line. A line
// whose quotes do not balance opens or closes a string that spans lines, and
// reading it alone would take a closing quote for an opening one, so all of
// such a line counts as unquoted.
func unquoted(line string) []bool {
	open := make([]bool, len(line))
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '\\' && quote != '\'' && i+1 < len(line):
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		default:
			open[i] = true
		}
	}
	if quote != 0 {
		for i := range open {
			open[i] = true
		}
	}
	return open
}

// statementEnds returns the [start, end) of each ; and && in line that is not
// quoted or escaped.
func statementEnds(line string) [][]int {
	open := unquoted(line)
	var ends [][]int
	for i := 0; i < len(line); i++ {
		switch {
		case !open[i]:
		case line[i] == ';':
			ends = append(ends, []int{i, i + 1})
		case line[i] == '&' && i+1 < len(line) && line[i+1] == '&' && open[i+1]:
			ends = append(ends, []int{i, i + 2})
			i++
		}
	}
	return ends
}

// unquotedIndex is strings.Index for a separator that is not quoted or
// escaped.
func unquotedIndex(text, separator string) int {
	open := unquoted(text)
	for i := 0; i+len(separator) <= len(text); i++ {
		if open[i] && strings.HasPrefix(text[i:], separator) {
			return i
		}
	}
	return -1
}

// Swallowed reports whether a script discards the failure of every command
// that runs reports true for: one followed by || and anything but a
// re-raise, or one that is the condition of an if, a while or a ! with no
// re-raise anywhere after it. A script with no such command swallows nothing.
// A line that Discard marked is swallowed whatever it does, and raises nothing.
func Swallowed(script string, runs func(command string) bool) bool {
	found := false
	for _, s := range statements(script) {
		if runs(s.command) {
			if !s.swallowed {
				return false
			}
			found = true
		}
	}
	return found
}

type statement struct {
	command   string
	swallowed bool
	// discarded is a swallowed failure that DiscardedCommands reports.
	discarded bool
}

// discardMark ends a line whose every failure is thrown away by the call that
// runs it, whatever the line does with one itself.
const discardMark = " || true # status discarded"

var discardedLine = regexp.MustCompile(`(?m)^.*` + regexp.QuoteMeta(discardMark) + `$`)

// Discard returns line written so that its failures read as swallowed, and an
// exit in it as raising nothing. || true is enough unless line has an || or a
// re-raise of its own, or runs a command that the || true does not reach. Only
// the last line of a multi-line command is covered.
func Discard(line string) string {
	enough := !Reraises(line) && !strings.Contains(line, "||")
	for _, s := range statements(line + " || true\nexit 1") {
		enough = enough && (s.swallowed || s.command == "exit 1")
	}
	if enough {
		return line + " || true"
	}
	return line + discardMark
}

// harmless reports whether a command is true, : or exit 0, or an echo or printf
// that only prints: no redirect but >&2, no pipe, no variable set, and no Azure
// logging command, which can fail the task. A bare exit is not: it raises the
// status it is handed.
func harmless(command string) bool {
	words := strings.Fields(command)
	if len(words) == 0 {
		return false
	}
	switch words[0] {
	case "true", ":":
		return true
	case "exit":
		return len(words) == 2 && words[1] == "0"
	case "echo", "printf":
		return !strings.ContainsAny(strings.ReplaceAll(command, ">&2", ""), ">|") &&
			!strings.Contains(command, "##vso[") && !slices.Contains(words, "-v")
	}
	return false
}

// quiet reports whether a command only opens or closes a block, or is harmless.
func quiet(command string) bool {
	words := strings.Fields(command)
	for len(words) > 0 && closers[words[0]] {
		words = words[1:]
	}
	return len(words) == 0 || harmless(strings.Join(words, " "))
}

// statements returns the script's statements that run something, each with
// whether the script discards its failure there.
func statements(script string) []statement {
	var found []statement
	var owners []int
	var ends []int
	var relaxed []bool
	var raw []string
	errexit := true
	// loud is the last statement that does more than print, and asked holds the
	// conditions that may have the last word on a failure.
	loud, asked := -1, map[int]bool{}
	text := joinContinuations(script)
	textReraise, lineStart := lastReraise(discardedLine.ReplaceAllStringFunc(text, func(line string) string {
		return strings.Repeat(" ", len(line))
	})), 0
	for _, line := range strings.Split(text, "\n") {
		marked := strings.HasSuffix(line, discardMark)
		lineReraise, start, or := lastReraise(line), 0, -1
		for _, end := range append(statementEnds(line), []int{len(line), len(line)}) {
			if or < start {
				or = len(line)
				if i := unquotedIndex(line[start:], "||"); i >= 0 {
					or = start + i
				}
			}
			handled := or < end[0]
			command := line[start:min(or, end[0])]
			later := lineStart + end[0]
			if close := parenCondition(command); close >= 0 {
				later = lineStart + start + close
			}
			start = end[1]

			inner, masked, outer := substitutions(command)
			words := Words(outer)
			if trimmed := strings.TrimSpace(command); trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			raw, ends, relaxed = append(raw, command), append(ends, later), append(relaxed, !errexit)
			errexit = setsErrexit(words, errexit)
			conditional := false
			for len(words) > 0 && conditions[words[0]] {
				words, conditional = words[1:], true
			}
			collected := handled && onlyAssignment(line[or+2:end[0]])
			swallowed := marked || conditional && textReraise < later ||
				handled && collected && textReraise < later ||
				handled && !collected && lineReraise < or+2 && !groupReraises(text, lineStart+or+2) &&
					(strings.TrimSpace(line[or+2:]) != "" || !nextLineBareReraise(text[lineStart+or:]))
							// What follows an && is not examined, and an || in a comment is none.
			chained, commented := end[1]-end[0] == len("&&"), strings.Contains(command, " #")
			discarded := marked || swallowed && handled && !chained && !commented && harmless(line[or+2:end[0]])
			if !quiet(command) || handled && !harmless(line[or+2:end[0]]) {
				loud = len(raw) - 1
			}
			if conditional && !handled && textReraise < 0 {
				asked[len(raw)-1] = true
			}
			for _, script := range inner {
				for _, s := range statements(script) {
					found, owners = append(found, statement{s.command, s.swallowed || masked || swallowed, discarded}), append(owners, len(raw)-1)
				}
			}
			if len(words) == 0 || Passive(words) || tests[words[0]] {
				continue
			}
			found, owners = append(found, statement{strings.Join(words, " "), swallowed, discarded}), append(owners, len(raw)-1)
		}
		lineStart += len(line) + 1
	}
	// Under set +e a failure is lost when something runs after it and nothing
	// reads its status, or when a case on the status lets a failing code by.
	for i, owner := range owners {
		found[i].discarded = found[i].discarded || asked[owner] && loud == owner
		after := text[ends[owner]:]
		if relaxed[owner] && (runsLater(raw[owner+1:]) && !readsStatus.MatchString(after) || acceptsFailure(after)) {
			found[i].swallowed = true
		}
	}
	return found
}

// groupReraises reports whether the { ... } group or ( ... ) subshell that
// opens right at from, the end of an ||, closes on a later line with a
// re-raise inside it. A group that closes on its own line is read by the
// line's own re-raise check, and one that never closes is left to it too.
func groupReraises(text string, from int) bool {
	rest := text[from:]
	body := strings.TrimLeft(rest, " \t")
	if body == "" || (body[0] != '{' && body[0] != '(') {
		return false
	}
	opener, closer := body[0], byte('}')
	if opener == '(' {
		closer = ')'
	}
	start := from + len(rest) - len(body)
	open := unquoted(text[start:])
	depth := 0
	for i := start; i < len(text); i++ {
		if !open[i-start] {
			continue
		}
		switch text[i] {
		case opener:
			depth++
		case closer:
			if depth--; depth == 0 {
				if !strings.Contains(text[start:i], "\n") {
					return false
				}
				// Keep the preceding || so a bare exit or return at the start
				// of the group is recognised as preserving the failure.
				return lastReraise("|| "+text[start:i]) >= 0
			}
		}
	}
	return false
}

// parenCondition returns where an if (...) condition ends, or -1, so that
// PowerShell's if (...) { exit 1 } counts as a re-raise.
func parenCondition(command string) int {
	open := strings.IndexByte(command, '(')
	if open < 0 || !parenKeywords[strings.TrimSpace(command[:open])] {
		return -1
	}
	depth := 0
	for i := open; i < len(command); i++ {
		switch command[i] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

var parenKeywords = set("if", "elif", "while")

var readsStatus = regexp.MustCompile(`\$\?|PIPESTATUS`)

// closers end a block or name a case branch, running nothing themselves.
var closers = set("fi", "done", "esac", "then", "else", "do", "{", "}")

func runsLater(commands []string) bool {
	return slices.ContainsFunc(commands, func(command string) bool {
		words := Words(command)
		return len(words) > 0 && !closers[words[0]] && !strings.HasSuffix(words[0], ")")
	})
}

// EndsRelaxed reports whether a script leaves set +e on at its end.
func EndsRelaxed(script string) bool {
	errexit := true
	for _, command := range Commands(script) {
		errexit = setsErrexit(Words(command), errexit)
	}
	return !errexit
}

// setsErrexit returns whether bash -e is on after words run.
func setsErrexit(words []string, errexit bool) bool {
	if len(words) == 0 || words[0] != "set" {
		return errexit
	}
	for i, word := range words[1:] {
		switch {
		case (word == "-o" || word == "+o") && i+2 < len(words) && words[i+2] == "errexit":
			errexit = word == "-o"
		case len(word) > 1 && (word[0] == '-' || word[0] == '+') && word[1] != 'o' && strings.Contains(word, "e"):
			errexit = word[0] == '-'
		}
	}
	return errexit
}

var statusCase = regexp.MustCompile(`(?s)\bcase\s+"?\$\{?(\?|[A-Za-z_]\w*)\}?"?\s+in\b(.*?)\besac\b`)

// acceptsFailure reports whether a case on the exit status lets a non-zero
// code through, as case $rc in 0|1) does for a scanner's findings.
func acceptsFailure(text string) bool {
	m := statusCase.FindStringSubmatch(text)
	if m == nil || m[1] != "?" && !strings.Contains(text, m[1]+"=$?") {
		return false
	}
	for _, branch := range strings.Split(m[2], ";;") {
		pattern, body, ok := strings.Cut(branch, ")")
		if !ok {
			continue
		}
		for _, code := range strings.Split(strings.Trim(strings.TrimSpace(pattern), "("), "|") {
			if n, err := strconv.Atoi(strings.TrimSpace(code)); err == nil && n != 0 && !reraise.MatchString(body) {
				return true
			}
		}
	}
	return false
}

// Substitutions returns the scripts a command runs in $(...) outside its
// program word, and whether it hides their status (all but OUT=$(tool) do).
func Substitutions(command string) (inner []string, masked bool) {
	inner, masked, _ = substitutions(command)
	return inner, masked
}

// substitutions also returns the command with those scripts emptied.
func substitutions(command string) (inner []string, masked bool, outer string) {
	words := split(strings.TrimSpace(command), false)
	program := false
	for i, word := range words {
		assignment := !program && strings.Contains(word, "=")
		if !assignment && !program {
			program = true
			continue
		}
		var scripts []string
		scripts, words[i] = substituted(word)
		inner = append(inner, scripts...)
	}
	return inner, program, strings.Join(words, " ")
}

// substituted skips one-word scripts: $(pwd), or Azure's $(Build.Reason) macro.
func substituted(word string) ([]string, string) {
	var scripts []string
	var kept strings.Builder
	quoted := false
	for i := 0; i < len(word); i++ {
		c := word[i]
		if c == '\'' {
			quoted = !quoted
		}
		if quoted || c != '$' || i+1 >= len(word) || word[i+1] != '(' || i+2 < len(word) && word[i+2] == '(' {
			kept.WriteByte(c)
			continue
		}
		depth, end := 0, len(word)
		for j := i + 1; j < len(word); j++ {
			if word[j] == '(' {
				depth++
			} else if word[j] == ')' {
				if depth--; depth == 0 {
					end = j
					break
				}
			}
		}
		if script := word[i+2 : end]; len(strings.Fields(script)) > 1 {
			scripts = append(scripts, script)
			kept.WriteString("$()")
		} else {
			kept.WriteString(word[i:min(end+1, len(word))])
		}
		i = end
	}
	return scripts, kept.String()
}

// Reraises reports whether the script fails the build itself, as
// `exit 1` after reading a tool's report does.
func Reraises(script string) bool {
	return lastReraise(script) >= 0
}

// bareReraise matches an exit or return without a status directly after ||,
// or as the first command of the group or subshell that follows it. Such a
// command keeps the status of the command that failed.
var bareReraise = regexp.MustCompile(`\|\|[ \t\r\n]*(?:[({][ \t\r\n]*)*(exit|return)`)

// endsBareReraise reports whether the exit or return ending at end has no
// arguments and is not piped or sent to the background.
func endsBareReraise(text string, end int) bool {
	rest := text[end:]
	trimmed := strings.TrimLeft(rest, " \t\r")
	if trimmed == "" {
		return true
	}
	switch trimmed[0] {
	case '\n', ';', ')':
		return true
	case '#':
		return len(trimmed) < len(rest)
	case '&':
		return strings.HasPrefix(trimmed, "&&")
	}
	return false
}

// nextLineBareReraise reports whether an || that ends a line is followed on a
// later line by a bare exit or return.
func nextLineBareReraise(text string) bool {
	m := bareReraise.FindStringSubmatchIndex(text)
	return m != nil && m[0] == 0 && endsBareReraise(text, m[3])
}

// lastReraise returns where the last re-raise in text starts, or -1.
func lastReraise(text string) int {
	last := -1
	if matches := reraise.FindAllStringIndex(text, -1); len(matches) > 0 {
		last = matches[len(matches)-1][0]
	}
	if !strings.Contains(text, "||") {
		return last
	}
	matches := bareReraise.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return last
	}
	open := unquoted(text)
	for _, m := range matches {
		if m[2] <= last || !open[m[0]] || !endsBareReraise(text, m[3]) {
			continue
		}
		commented := false
		for i := strings.LastIndexByte(text[:m[0]], '\n') + 1; i < m[0]; i++ {
			if text[i] == '#' && open[i] && (i == 0 || strings.ContainsRune(" \t\n;|&", rune(text[i-1]))) {
				commented = true
				break
			}
		}
		if !commented {
			last = m[2]
		}
	}
	return last
}

// skipHeredoc returns where a heredoc's body ends: the end of the line that
// holds only its delimiter, or of the text.
func skipHeredoc(text string, newline int, delimiter string) int {
	for start := newline + 1; start < len(text); {
		end := strings.IndexByte(text[start:], '\n')
		if end < 0 {
			end = len(text) - start
		}
		if strings.TrimSpace(text[start:start+end]) == delimiter {
			return start + end
		}
		start += end + 1
	}
	return len(text)
}

// namingFlags take a value that names something - a binary, a package, an
// image tag - rather than running it. -m is not one: "python -m pyright"
// runs what it names, and a commit message is quoted anyway.
var namingFlags = set("--bin", "--package", "--chart", "--charts", "--tag", "-t", "--name", "--title",
	"--message", "--author", "--label", "--target", "--repo")

var (
	shells     = set("bash", "sh", "zsh", "dash", "pwsh", "powershell", "cmd", "julia", "R", "Rscript")
	buildTools = set("sbt", "sbtn", "sbt.bat", "mill", "millw", "mill.bat")
)

// plainToken matches a quoted flag value that is a single plain token, with
// no whitespace, glob, expansion or inline code in it.
var plainToken = regexp.MustCompile(`^[\w.:/@+=,-]+$`)

// Invoked keeps the words that can name what a command runs. A quoted
// argument to a flag is text, a commit message or a licence holder, unless
// the command is a shell running it as a script or a build tool running each
// argument as a task; a naming flag's value names a thing rather than running
// it. A quoted value that is a plain token is kept unquoted: it is usually
// a value that happens to be quoted, like --log-level "debug", rather than
// prose, a glob, inline code or an expansion.
func Invoked(words []string) []string {
	if len(words) == 0 {
		return nil
	}
	base := filepath.Base(words[0])
	keepQuoted := shells[base] || buildTools[base]
	kept := []string{words[0]}
	for i := 1; i < len(words); i++ {
		flag := strings.HasPrefix(words[i-1], "-")
		quoted := strings.ContainsAny(words[i][:1], `"'`)
		if flag && namingFlags[words[i-1]] {
			continue
		}
		if !flag || !quoted || keepQuoted {
			kept = append(kept, words[i])
			continue
		}
		value := strings.Trim(words[i], `"'`)
		if !plainToken.MatchString(value) {
			continue
		}
		kept = append(kept, value)
	}
	return kept
}

// SwallowedCommand reports whether script, one of whose Commands is command,
// discards that command's failure wherever it appears.
func SwallowedCommand(script, command string) bool {
	return SwallowedCommands(script)(command)
}

// SwallowedCommands reads script once and reports, for any of its Commands,
// whether the script discards that command's failure wherever it appears.
func SwallowedCommands(script string) func(command string) bool {
	return everywhere(script, func(s statement) bool { return s.swallowed })
}

// DiscardedCommands is SwallowedCommands for failures nothing can bring back:
// handed to a harmless command, or read by a condition with only harmless
// commands after it. Any other swallowed failure, such as one that is collected
// or handed to a command that may exit, is not reported.
func DiscardedCommands(script string) func(command string) bool {
	return everywhere(script, func(s statement) bool { return s.discarded })
}

// everywhere reports, for any of a script's Commands, whether lost holds
// wherever the command appears.
func everywhere(script string, lost func(statement) bool) func(command string) bool {
	swallowed := map[string]bool{}
	for _, s := range statements(script) {
		all, seen := swallowed[s.command]
		swallowed[s.command] = lost(s) && (all || !seen)
	}
	return func(command string) bool {
		words := Words(command)
		for len(words) > 0 && conditions[words[0]] {
			words = words[1:]
		}
		return swallowed[strings.Join(words, " ")]
	}
}

// Lines returns a script's command lines as written, || and all: line
// continuations joined, and blank lines, comments and heredoc bodies left
// out.
func Lines(script string) []string {
	text := joinContinuations(script)
	var lines []string
	for i := 0; i < len(text); {
		end := strings.IndexByte(text[i:], '\n')
		if end < 0 {
			end = len(text) - i
		}
		line := text[i : i+end]
		next := i + end + 1
		if m := heredoc.FindStringSubmatch(line); m != nil {
			next = skipHeredoc(text, i+end, m[1]) + 1
		}
		if trimmed := strings.TrimSpace(line); trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			lines = append(lines, trimmed)
		}
		i = next
	}
	return lines
}
