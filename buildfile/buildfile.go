// Package buildfile reads the settings in Gradle and Maven build files that
// let a failing check pass the build.
package buildfile

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MustacheCase/zanadir/internal/shell"
	"github.com/MustacheCase/zanadir/models"
)

// maxFileBytes is the largest build file read.
const maxFileBytes = 4 << 20

// state is what a module does with a check's failures.
type state int

const (
	// unset leaves the decision to a parent, or to the default, which fails.
	unset state = iota
	fails
	ignored
	// unclear is a setting decided by a condition or an expression.
	unclear
)

// setting is one module's state, and where an ignoring one is written.
type setting struct {
	state state
	file  string
	text  string
	// every says a Gradle setting covers all Test tasks.
	every bool
}

// module is one module a build command checks.
type module struct {
	setting
	dir string
	// unread is a module whose build file could not be read.
	unread bool
}

// Files answers for the build files of one repository. It parses each file
// once, so it is for a single scan and not for use by several goroutines.
type Files struct {
	root   string
	ignore func(string) bool
	gradle map[string]parsedGradle
	poms   map[string]parsedPOM
}

type parsedGradle struct {
	project gradleProject
	ok      bool
}

type parsedPOM struct {
	pom pom
	ok  bool
}

// New reads build files under root, leaving out those ignore accepts.
func New(root string, ignore func(string) bool) *Files {
	return &Files{root: root, ignore: ignore, gradle: map[string]parsedGradle{}, poms: map[string]parsedPOM{}}
}

// gradleFile is the settings a Gradle build file holds for kind.
func (f *Files) gradleFile(fsys fs.FS, kind, name string) (gradleProject, bool) {
	key := kind + "\x00" + name
	parsed, seen := f.gradle[key]
	if !seen {
		var text string
		if text, parsed.ok = f.read(fsys, name); parsed.ok {
			parsed.project = readGradle(kind, name, text)
		}
		f.gradle[key] = parsed
	}
	return parsed.project, parsed.ok
}

// pomFile is the POM at name, false when it cannot be read.
func (f *Files) pomFile(fsys fs.FS, name string) (pom, bool) {
	parsed, seen := f.poms[name]
	if !seen {
		var text string
		if text, parsed.ok = f.read(fsys, name); parsed.ok {
			parsed.pom, parsed.ok = readPOM(text)
		}
		f.poms[name] = parsed
	}
	return parsed.pom, parsed.ok
}

// invocation is one Gradle or Maven command.
type invocation struct {
	maven bool
	// dir is where the build starts, slash-separated from the repository root.
	dir string
	// only are the module directories the command names; empty is all.
	only []string
	// aggregate is a Gradle command that runs more test tasks than test, and
	// otherTask one that names such a task.
	aggregate, otherTask bool
	// integration is a Maven phase that runs Failsafe's tests too.
	integration bool
	// profiles and properties are Maven's -P and -D.
	profiles   []string
	properties map[string]string
}

// Check says what the build files do to the commands of run that match
// accepts: advisory when no module they check can fail, partial when only
// some can, unknown when a condition decides. The verdict is empty when the
// settings change nothing or cannot be located.
func (f *Files) Check(kind, workingDirectory, run string, match func(string) bool) models.BuildCheck {
	root, err := os.OpenRoot(f.root)
	if err != nil {
		return models.BuildCheck{}
	}
	defer func() { _ = root.Close() }()

	var result []module
	dir, known := path.Clean("./"+filepath.ToSlash(workingDirectory)), true
	for _, command := range shell.Commands(run) {
		// A check run inside $(...) can fail the step whatever the files say.
		if substituted(command, match) {
			return models.BuildCheck{}
		}
		words := shell.Words(shell.NormalizeCommand(command))
		if len(words) == 0 {
			continue
		}
		words = shell.Invoked(words)
		if words[0] == "cd" || words[0] == "pushd" {
			dir, known = changeDir(dir, known, words[1:])
			continue
		}
		if !match(command) {
			continue
		}
		inv, ok := parse(kind, dir, words)
		if !ok || !known {
			return models.BuildCheck{}
		}
		modules := f.modules(root.FS(), kind, inv)
		// One command that can fail makes the step able to.
		if len(modules) == 0 || !slices.ContainsFunc(modules, func(m module) bool { return m.state == ignored || m.state == unclear }) {
			return models.BuildCheck{}
		}
		result = append(result, modules...)
	}
	return verdict(kind, result)
}

// substituted reports whether a substitution in command runs a check.
func substituted(command string, match func(string) bool) bool {
	for _, open := range []string{"$(", "`"} {
		rest := command
		for {
			i := strings.Index(rest, open)
			if i < 0 {
				break
			}
			rest = rest[i+len(open):]
			if match(strings.TrimSpace(strings.TrimRight(strings.TrimSpace(rest), ")`\"'"))) {
				return true
			}
		}
	}
	return false
}

func changeDir(dir string, known bool, args []string) (string, bool) {
	if len(args) != 1 {
		return dir, false
	}
	to := unquote(args[0])
	if strings.ContainsAny(to, "$`*?~") || path.IsAbs(to) || to == "-" {
		return dir, false
	}
	return path.Join(dir, to), known
}

func unquote(word string) string {
	return strings.Trim(word, `"'`)
}

// parse reads a command of the build system the setting belongs to.
func parse(kind, dir string, words []string) (invocation, bool) {
	switch strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(path.Base(unquote(words[0]))), ".bat"), ".cmd") {
	case "gradle", "gradlew":
		return parseGradle(kind, dir, words[1:])
	case "mvn", "mvnw":
		if kind == models.TestFailures {
			return parseMaven(dir, words[1:])
		}
	}
	return invocation{}, false
}

// option reads a flag's value, written as its next word or after "=".
func option(words []string, i *int, names ...string) (string, bool) {
	word := unquote(words[*i])
	for _, name := range names {
		if word == name && *i+1 < len(words) {
			*i++
			return unquote(words[*i]), true
		}
		if value, ok := strings.CutPrefix(word, name+"="); ok {
			return unquote(value), true
		}
	}
	return "", false
}

func (f *Files) modules(fsys fs.FS, kind string, inv invocation) []module {
	if !fs.ValidPath(inv.dir) {
		return nil
	}
	if inv.maven {
		return f.mavenModules(fsys, inv)
	}
	return f.gradleModules(fsys, kind, inv)
}

// read returns a build file, or false when there is none to read.
func (f *Files) read(fsys fs.FS, name string) (string, bool) {
	if f.ignore != nil && f.ignore(filepath.Join(f.root, filepath.FromSlash(name))) {
		return "", false
	}
	file, err := fsys.Open(name)
	if err != nil {
		return "", false
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxFileBytes))
	if err != nil {
		return "", false
	}
	return string(data), true
}

func isDir(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && info.IsDir()
}

func verdict(kind string, modules []module) models.BuildCheck {
	// Two commands may check the same module.
	seen := map[string]bool{}
	var files []string
	var first setting
	total, weak, doubtful := 0, 0, 0
	for _, m := range modules {
		key := m.dir + "\x00" + fmt.Sprint(m.state) + m.file
		if seen[key] {
			continue
		}
		seen[key] = true
		total++
		switch m.state {
		case ignored:
			if weak++; weak == 1 {
				first = m.setting
			}
			if !slices.Contains(files, m.file) {
				files = append(files, m.file)
			}
		case unclear:
			doubtful++
		}
	}
	check := models.BuildCheck{}
	switch {
	case total > 0 && weak == total:
		check.Verdict = "advisory"
	case weak > 0 && weak+doubtful < total:
		check.Verdict = "partial"
	case weak+doubtful > 0:
		return models.BuildCheck{Verdict: "unknown"}
	default:
		return check
	}

	subject := "test failures"
	if kind == models.AndroidLint {
		subject = "lint errors"
	}
	if check.Verdict == "partial" {
		subject += fmt.Sprintf(" in %d of %d modules", weak, total)
	}
	slices.Sort(files)
	where, sets := files[0], "sets"
	if len(files) > 1 {
		where, sets = fmt.Sprintf("%s and %d more", files[0], len(files)-1), "set"
	} else {
		check.Repair = fmt.Sprintf("remove `%s` from %s", first.text, first.file)
	}
	check.Reason = fmt.Sprintf("%s %s `%s`, so %s do not fail the build", where, sets, first.text, subject)
	return check
}
