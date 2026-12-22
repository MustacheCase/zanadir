package buildfile

import (
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/utils"
)

// The tasks each setting governs, with the project path before them.
var gradleTasks = map[string]*regexp.Regexp{
	models.TestFailures: regexp.MustCompile(`^(:?(?:[\w.-]+:)*)(?:test|check|build)$`),
	models.AndroidLint:  regexp.MustCompile(`^(:?(?:[\w.-]+:)*)lint(?:[A-Z]\w*)?$`),
}

func parseGradle(kind, dir string, words []string) (invocation, bool) {
	inv := invocation{dir: dir}
	var paths []string
	all := false
	for i := 0; i < len(words); i++ {
		if value, ok := option(words, &i, "-p", "--project-dir"); ok {
			if path.IsAbs(value) {
				return inv, false
			}
			inv.dir = path.Join(dir, value)
			continue
		}
		// Another build file or an init script may say anything.
		if _, ok := option(words, &i, "-b", "--build-file", "-I", "--init-script"); ok {
			return inv, false
		}
		if _, ok := option(words, &i, "-x", "--exclude-task", "--tests"); ok {
			continue
		}
		m := gradleTasks[kind].FindStringSubmatch(unquote(words[i]))
		if m == nil {
			continue
		}
		if m[1] == "" {
			all = true
			continue
		}
		paths = append(paths, path.Join(".", strings.ReplaceAll(strings.Trim(m[1], ":"), ":", "/")))
	}
	if !all {
		for _, p := range paths {
			inv.only = append(inv.only, path.Join(inv.dir, p))
		}
	}
	return inv, all || len(paths) > 0
}

var (
	gradleBuildFiles    = []string{"build.gradle.kts", "build.gradle"}
	gradleSettingsFiles = []string{"settings.gradle.kts", "settings.gradle"}
	androidModule       = regexp.MustCompile(`(?i)\bandroid\b`)
)

// gradleProject is one build file's settings: for its own project, and for
// the projects below it that allprojects or subprojects configure.
type gradleProject struct {
	own, below setting
	android    bool
}

func (f *Files) gradleModules(fsys fs.FS, kind string, inv invocation) []module {
	exists := func(dir string, names []string) bool {
		return slices.ContainsFunc(names, func(name string) bool {
			_, err := fs.Stat(fsys, path.Join(dir, name))
			return err == nil
		})
	}
	if !exists(inv.dir, gradleBuildFiles) && !exists(inv.dir, gradleSettingsFiles) {
		return nil
	}

	projects := map[string]gradleProject{}
	var dirs []string
	_ = fs.WalkDir(fsys, inv.dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return nil
		}
		if name != inv.dir {
			base := entry.Name()
			// A directory with its own settings file is another build.
			if strings.HasPrefix(base, ".") || utils.IsDependencyDir(base) || utils.IsTestDir(base) ||
				base == "build" || base == "buildSrc" || base == "src" || exists(name, gradleSettingsFiles) {
				return fs.SkipDir
			}
		}
		for _, file := range gradleBuildFiles {
			if text, ok := f.read(fsys, path.Join(name, file)); ok {
				projects[name] = readGradle(kind, path.Join(name, file), text)
				dirs = append(dirs, name)
				break
			}
		}
		return nil
	})

	// checks reports whether a module has anything for the command to check.
	checks := func(dir string) bool {
		if kind == models.AndroidLint {
			return projects[dir].android && isDir(fsys, path.Join(dir, "src"))
		}
		sources, _ := fs.ReadDir(fsys, path.Join(dir, "src"))
		return slices.ContainsFunc(sources, func(e fs.DirEntry) bool {
			return e.IsDir() && strings.Contains(strings.ToLower(e.Name()), "test")
		})
	}
	effective := func(dir string) setting {
		if own := projects[dir].own; own.state != unset {
			return own
		}
		for parent := dir; parent != inv.dir; {
			parent = path.Dir(parent)
			if below := projects[parent].below; below.state != unset {
				return below
			}
		}
		return setting{state: fails}
	}

	selected := dirs
	if len(inv.only) > 0 {
		// A project path mapped to another directory cannot be followed.
		if slices.ContainsFunc(inv.only, func(dir string) bool { _, ok := projects[dir]; return !ok }) {
			return nil
		}
		selected = inv.only
	}
	others := slices.ContainsFunc(selected, checks)
	var modules []module
	for _, dir := range selected {
		own := projects[dir].own.state
		// A module with its own setting counts even with sources elsewhere,
		// but a root project without any only holds the others together.
		holder := dir == inv.dir && others && !isDir(fsys, path.Join(dir, "src"))
		if checks(dir) || own != unset && !holder {
			modules = append(modules, module{setting: effective(dir), dir: dir})
		}
	}
	return modules
}

// statement is a line of a build file and the headers of the blocks around it.
type statement struct {
	text     string
	previous string
	blocks   []string
}

// statements splits a Gradle script into lines and blocks, leaving out
// comments and reading braces inside strings as text.
func statements(script string) []statement {
	var (
		result   []statement
		blocks   []string
		current  strings.Builder
		previous string
	)
	end := func() {
		if text := strings.TrimSpace(current.String()); text != "" {
			result = append(result, statement{text: text, previous: previous, blocks: slices.Clone(blocks)})
			previous = text
		}
		current.Reset()
	}
	for i := 0; i < len(script); i++ {
		rest := script[i:]
		switch c := script[i]; {
		case strings.HasPrefix(rest, "//"):
			if n := strings.IndexByte(rest, '\n'); n >= 0 {
				i += n - 1
			} else {
				i = len(script)
			}
		case strings.HasPrefix(rest, "/*"):
			if n := strings.Index(rest[2:], "*/"); n >= 0 {
				i += n + 3
			} else {
				i = len(script)
			}
		case c == '"' || c == '\'':
			n := stringLength(rest)
			current.WriteString(rest[:n])
			i += n - 1
		case c == '{':
			header := strings.TrimSpace(current.String())
			current.Reset()
			// A brace may sit on the line after its header.
			if header == "" {
				header = previous
			}
			blocks = append(blocks, header)
			previous = ""
		case c == '}':
			end()
			if len(blocks) > 0 {
				blocks = blocks[:len(blocks)-1]
			}
			previous = ""
		case c == '\n' || c == ';':
			end()
		default:
			current.WriteByte(c)
		}
	}
	end()
	return result
}

// stringLength is the length of the string literal s starts with, quotes and
// all. An unterminated one ends with its line.
func stringLength(s string) int {
	quote := s[:1]
	if triple := strings.Repeat(quote, 3); strings.HasPrefix(s, triple) {
		if n := strings.Index(s[3:], triple); n >= 0 {
			return n + 6
		}
		return len(s)
	}
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case quote[0]:
			return i + 1
		case '\n':
			return i
		}
	}
	return len(s)
}

// gradleSetting is how one setting is written: the assignment, the block or
// receiver it must belong to, and the value that ignores failures.
type gradleSetting struct {
	assignment, context *regexp.Regexp
	ignoring, failing   string
}

func assignment(names string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[\s.)])(?:` + names + `)(?:\s*=\s*|\s*\(\s*|\s+)([^=\s(].*?)\s*\)?$`)
}

var gradleSettings = map[string]gradleSetting{
	models.AndroidLint: {
		assignment: assignment(`abortOnError|isAbortOnError|setAbortOnError`),
		context:    regexp.MustCompile(`^(?:android\.)?lint(?:Options)?\b|<\s*(?:[\w.]*\.)?Lint(?:Options|Extension)?\s*>`),
		ignoring:   "false",
		failing:    "true",
	},
	// Only the Test tasks: detekt, Checkstyle and others have ignoreFailures
	// too. A task of another name, such as integrationTest, is left out, since
	// its setting says nothing about the rest of the tests.
	models.TestFailures: {
		assignment: assignment(`ignoreFailures|isIgnoreFailures|setIgnoreFailures`),
		context: regexp.MustCompile(`^(?:project\.)?(?:tasks\.)?test(?:\.configure\w*)?$` +
			`|\bwithType\s*(?:<\s*(?:[\w.]*\.)?Test\s*>|\(\s*(?:type\s*:\s*)?(?:[\w.]*\.)?Test(?:::class(?:\.java)?|\.class)?\s*[,)])` +
			`|\b(?:named|getByName)\s*(?:<\s*Test\s*>)?\s*\(\s*["']test["']` +
			`|\bunitTests(?:\.| )all\b`),
		ignoring: "true",
		failing:  "false",
	},
}

var (
	conditionalBlock = regexp.MustCompile(`^(?:else\b|if\b|when\b|switch\b|for\b|while\b|project\s*\(|configure\s*\()`)
	// bareCondition is an if whose one statement is on the next line.
	bareCondition    = regexp.MustCompile(`^(?:else\s+)?if\s*\(.*\)$|^else$`)
	closureParameter = regexp.MustCompile(`^[\w.\s,]*->\s*`)
)

func readGradle(kind, file, script string) gradleProject {
	spec := gradleSettings[kind]
	project := gradleProject{android: androidModule.MatchString(script)}
	for _, s := range statements(script) {
		text := closureParameter.ReplaceAllString(s.text, "")
		m := spec.assignment.FindStringSubmatchIndex(text)
		if m == nil {
			continue
		}
		receiver := strings.TrimRight(strings.TrimSpace(text[:m[0]]), ".")
		inContext := spec.context.MatchString(receiver) || slices.ContainsFunc(s.blocks, spec.context.MatchString) ||
			spec.context.MatchString(strings.Join(s.blocks, " "))
		if !inContext {
			continue
		}

		conditional := conditionalBlock.MatchString(text) || bareCondition.MatchString(s.previous) ||
			slices.ContainsFunc(s.blocks, conditionalBlock.MatchString)
		value := setting{state: unclear, file: file, text: text}
		switch text[m[2]:m[3]] {
		case spec.ignoring:
			value.state = ignored
		case spec.failing:
			value.state = fails
		}
		scope := strings.Join(s.blocks, " ")
		every, sub := strings.Contains(scope, "allprojects"), strings.Contains(scope, "subprojects")
		if !sub {
			apply(&project.own, value, conditional)
		}
		if every || sub {
			apply(&project.below, value, conditional)
		}
	}
	return project
}

// apply records a later line over an earlier one. Under a condition it only
// casts doubt, and only when it would not keep failures failing.
func apply(to *setting, value setting, conditional bool) {
	if !conditional {
		*to = value
		return
	}
	if value.state != fails && to.state != ignored {
		*to = setting{state: unclear, file: value.file, text: value.text}
	}
}
