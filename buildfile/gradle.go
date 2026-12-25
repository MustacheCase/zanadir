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
		word := unquote(words[i])
		task := word[strings.LastIndex(word, ":")+1:]
		m := gradleTasks[kind].FindStringSubmatch(word)
		if m == nil {
			// Another test task, such as integrationTest, fails on its own.
			if kind == models.TestFailures && !strings.HasPrefix(word, "-") && strings.HasSuffix(task, "Test") {
				inv.otherTask = true
			}
			continue
		}
		if kind == models.TestFailures && task != "test" {
			inv.aggregate = true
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
	// otherTests says the file adds a Test task besides test, and layout that
	// it says itself where the sources are.
	otherTests, layout bool
}

var (
	anotherTestTask = regexp.MustCompile(`\b(?:register|create)\s*<\s*Test\s*>|\b(?:register|create|task)\b[^\n]*(?:,\s*|type\s*:\s*)Test\b|\bjvm-test-suite\b|\btesting\s*\{`)
	sourceLayout    = regexp.MustCompile(`\bsourceSets\b`)
	includeWord     = regexp.MustCompile(`(?:^|[^\w.])include(?:Flat)?\b`)
	literalInclude  = regexp.MustCompile(`^include\s*\(?\s*(?:["'][^"'$]+["']\s*,\s*)*["'][^"'$]+["']\s*\)?$`)
	quoted          = regexp.MustCompile(`["']([^"']+)["']`)
)

// includedDirs are the project directories the settings file in dir lists, or
// false when the list cannot be read whole.
func (f *Files) includedDirs(fsys fs.FS, dir string) ([]string, bool) {
	for _, name := range gradleSettingsFiles {
		script, ok := f.read(fsys, path.Join(dir, name))
		if !ok {
			continue
		}
		if strings.Contains(script, "projectDir") {
			return nil, false
		}
		dirs := []string{dir}
		for _, s := range statements(script) {
			if strings.HasPrefix(s.text, "apply") {
				return nil, false
			}
			if !includeWord.MatchString(maskStrings(s.text)) {
				continue
			}
			if len(s.blocks) > 0 || !literalInclude.MatchString(s.text) {
				return nil, false
			}
			for _, m := range quoted.FindAllStringSubmatch(s.text, -1) {
				// "a:b" makes a and a/b both projects.
				project := dir
				for _, part := range strings.Split(strings.Trim(m[1], ":"), ":") {
					project = path.Join(project, part)
					if !slices.Contains(dirs, project) {
						dirs = append(dirs, project)
					}
				}
			}
		}
		return dirs, len(dirs) > 1
	}
	return nil, false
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
	load := func(name string) {
		for _, file := range gradleBuildFiles {
			if text, ok := f.read(fsys, path.Join(name, file)); ok {
				projects[name] = readGradle(kind, path.Join(name, file), text)
				dirs = append(dirs, name)
				break
			}
		}
	}
	if included, ok := f.includedDirs(fsys, inv.dir); ok {
		for _, name := range included {
			if fs.ValidPath(name) {
				load(name)
			}
		}
	} else {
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
			load(name)
			return nil
		})
	}

	// checks reports whether a module has anything for the command to check.
	checks := func(dir string) bool {
		if kind == models.AndroidLint {
			// A convention plugin may hide that a module is Android.
			_, err := fs.Stat(fsys, path.Join(dir, "src", "main", "AndroidManifest.xml"))
			return err == nil || projects[dir].android && isDir(fsys, path.Join(dir, "src"))
		}
		if projects[dir].layout {
			return true
		}
		sources, _ := fs.ReadDir(fsys, path.Join(dir, "src"))
		return slices.ContainsFunc(sources, func(e fs.DirEntry) bool {
			return e.IsDir() && strings.Contains(strings.ToLower(e.Name()), "test")
		})
	}
	declared := func(dir string) setting {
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
	otherTests := func(dir string) bool {
		for ; !projects[dir].otherTests; dir = path.Dir(dir) {
			if dir == inv.dir || dir == "." {
				return false
			}
		}
		return true
	}
	effective := func(dir string) setting {
		found := declared(dir)
		// A setting on test alone says nothing about the other test tasks.
		if found.state == ignored && !found.every && (inv.otherTask || inv.aggregate && otherTests(dir)) {
			found.state = unclear
		}
		return found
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
	// scope is the blocks' headers in one line.
	scope string
}

// Bounds on a script's blocks, which keep a hostile file from using up memory.
const (
	maxBlockDepth = 32
	maxHeader     = 200
)

// statements splits a Gradle script into lines and blocks, leaving out
// comments and reading braces inside strings as text. A script nested deeper
// than any real one is not read.
func statements(script string) []statement {
	var (
		result   []statement
		blocks   []string
		scope    string
		current  strings.Builder
		previous string
	)
	// Statements share blocks: it is only ever replaced, never written into.
	end := func() {
		if text := strings.TrimSpace(current.String()); text != "" {
			result = append(result, statement{text: text, previous: previous, blocks: blocks, scope: scope})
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
			if len(blocks) == maxBlockDepth {
				return nil
			}
			blocks = append(slices.Clip(blocks), header[:min(len(header), maxHeader)])
			scope = strings.Join(blocks, " ")
			previous = ""
		case c == '}':
			end()
			if len(blocks) > 0 {
				blocks = blocks[:len(blocks)-1]
				scope = strings.Join(blocks, " ")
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

// maskStrings blanks what is inside string literals, keeping every position.
func maskStrings(text string) string {
	masked := []byte(text)
	for i := 0; i < len(text); i++ {
		if c := text[i]; c == '"' || c == '\'' {
			n := stringLength(text[i:])
			for j := i + 1; j < i+n-1; j++ {
				masked[j] = '_'
			}
			i += n - 1
		}
	}
	return string(masked)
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
	conditionalBlock = regexp.MustCompile(`^(?:else\b|if\b|when\b|switch\b|for\b|while\b)`)
	// bareCondition is an if whose one statement is on the next line.
	bareCondition    = regexp.MustCompile(`^(?:else\s+)?if\s*\(.*\)$|^else$`)
	closureParameter = regexp.MustCompile(`^[\w.\s,]*->\s*`)
)

// plainBlocks are the headers of blocks that always run. Any other block, be
// it an if, a callback or a closure nothing may call, leaves its setting in doubt.
var plainBlocks = []*regexp.Regexp{
	regexp.MustCompile(`^(?:(?:project|allprojects|subprojects|afterEvaluate|tasks|test|android|lint|lintOptions|testOptions|unitTests|all|each|configure|configureEach)\b\.?)+(?:\s*\(\s*\))?$`),
	regexp.MustCompile(`^(?:(?:project|allprojects|subprojects|tasks)\.)*withType\s*(?:<\s*[\w.]+\s*>|\(\s*(?:type\s*:\s*)?[\w.]+(?:::class(?:\.java)?)?\s*\))\s*(?:\(\s*\))?(?:\s*\.\s*(?:all|each|configure|configureEach))?\s*(?:\(\s*\))?$`),
	regexp.MustCompile(`^(?:(?:project|tasks)\.)*(?:named|getByName)\s*(?:<\s*[\w.]+\s*>)?\s*\(\s*["']test["']\s*(?:,\s*[\w.]+(?:::class(?:\.java)?)?\s*)?\)(?:\s*\.\s*configure(?:Each)?)?$`),
	regexp.MustCompile(`^(?:(?:project|extensions)\.)?configure\s*<\s*[\w.]+\s*>\s*(?:\(\s*\))?$`),
}

func mayNotRun(header string) bool {
	return !slices.ContainsFunc(plainBlocks, func(plain *regexp.Regexp) bool { return plain.MatchString(header) })
}

// everyTestTask matches what configures all Test tasks, not test alone.
var everyTestTask = regexp.MustCompile(`\bwithType\b|\bunitTests(?:\.| )all\b`)

func readGradle(kind, file, script string) gradleProject {
	spec := gradleSettings[kind]
	project := gradleProject{
		android:    androidModule.MatchString(script),
		otherTests: anotherTestTask.MatchString(script),
		layout:     sourceLayout.MatchString(script),
	}
	for _, s := range statements(script) {
		text := closureParameter.ReplaceAllString(s.text, "")
		// Matched with strings blanked: a message may mention the setting.
		m := spec.assignment.FindStringSubmatchIndex(maskStrings(text))
		if m == nil {
			continue
		}
		receiver := strings.TrimRight(strings.TrimSpace(text[:m[0]]), ".")
		inContext := spec.context.MatchString(receiver) || slices.ContainsFunc(s.blocks, spec.context.MatchString) ||
			spec.context.MatchString(s.scope)
		if !inContext {
			continue
		}

		conditional := conditionalBlock.MatchString(text) || bareCondition.MatchString(s.previous) ||
			slices.ContainsFunc(s.blocks, mayNotRun)
		value := setting{state: unclear, file: file, text: text, every: everyTestTask.MatchString(s.scope + " " + receiver)}
		switch text[m[2]:m[3]] {
		case spec.ignoring:
			value.state = ignored
		case spec.failing:
			value.state = fails
		}
		every, sub := strings.Contains(s.scope, "allprojects"), strings.Contains(s.scope, "subprojects")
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
// casts doubt, and only when it would change what happens to failures.
func apply(to *setting, value setting, conditional bool) {
	if !conditional {
		*to = value
		return
	}
	if value.state != to.state && !(to.state == unset && value.state == fails) {
		*to = setting{state: unclear, file: value.file, text: value.text}
	}
}
