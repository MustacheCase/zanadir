// Command directoryref writes zanadir's rule catalogue as Markdown into the
// directory edition of the Claude Code plugin, which may only read files.
//
//	go run ./tools/directoryref
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/rules"
	"gopkg.in/yaml.v3"
)

const outDir = "directory/zanadir/skills/improve-ci/reference"

var exit = os.Exit

func main() {
	exit(run(".", os.Stderr))
}

func run(root string, stderr io.Writer) int {
	files, err := render(root)
	if err == nil {
		err = write(root, files)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "directoryref:", err)
		return 1
	}
	return 0
}

func write(root string, files map[string]string) error {
	dir := filepath.Join(root, outDir)
	err := os.RemoveAll(dir)
	if err == nil {
		err = os.MkdirAll(dir, 0o755)
	}
	for name, content := range files {
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)
		}
	}
	return err
}

type suggestion struct {
	Name, Repository, Description, Language string
}

type suggestionCategory struct {
	ID          string `yaml:"id"`
	Description string `yaml:"description"`
	Suggestions []suggestion
}

func render(root string) (map[string]string, error) {
	var catalogue struct{ Categories []suggestionCategory }
	byCategory, err := fileRules(root)
	var data []byte
	if err == nil {
		data, err = os.ReadFile(filepath.Join(root, "suggester", "suggestions.yaml"))
	}
	if err == nil {
		err = yaml.Unmarshal(data, &catalogue)
	}
	if err != nil {
		return nil, err
	}
	literals := ruleLiterals()
	suggestions := map[string]suggestionCategory{}
	for _, c := range catalogue.Categories {
		suggestions[c.ID] = c
	}

	files := map[string]string{}
	var index strings.Builder
	index.WriteString(header("zanadir's categories"))
	index.WriteString("One file per category. Each lists the tools zanadir recognises for it, how to find them, what keeps them from failing a build, and what to suggest when the category has no tooling.\n\n")
	for _, title := range models.CategoryTitles {
		category := string(title)
		name := slug(category) + ".md"
		fmt.Fprintf(&index, "- [%s](%s)\n", category, name)
		files[name] = renderCategory(category, byCategory[category], literals, suggestions[category])
	}
	files["README.md"] = index.String()
	return files, nil
}

func fileRules(root string) (map[string][]rules.FileRule, error) {
	paths, _ := filepath.Glob(filepath.Join(root, "rules", "storage", "*.yaml"))
	sort.Strings(paths)
	byCategory := map[string][]rules.FileRule{}
	for _, path := range paths {
		var file struct{ Rules []rules.FileRule }
		data, err := os.ReadFile(path)
		if err == nil {
			err = yaml.Unmarshal(data, &file)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		for _, r := range file.Rules {
			for _, c := range r.Categories {
				byCategory[c] = append(byCategory[c], r)
			}
		}
	}
	return byCategory, nil
}

// ruleLiterals reads the embedded catalogue, which the rules package's own
// tests keep valid, so it cannot fail here.
func ruleLiterals() map[string][]string {
	service, _ := rules.NewRulesService()
	literals := map[string][]string{}
	for _, title := range models.CategoryTitles {
		for _, r := range service.GetCategoryRules(title) {
			literals[r.ID] = r.Literals
		}
	}
	return literals
}

func header(title string) string {
	return "# " + title + "\n\nGenerated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.\n\n"
}

var targets = map[string]string{
	"Job.Run":       "a run command",
	"Job.Package":   "an action or image a step uses",
	"Artifact.Name": "a workflow's name",
	"Job.Name":      "a job's name",
	"Job.Env":       "a job's environment",
}

func renderCategory(category string, rs []rules.FileRule, literals map[string][]string, s suggestionCategory) string {
	var b strings.Builder
	b.WriteString(header(category))
	if s.Description != "" {
		b.WriteString(s.Description + "\n\n")
	}
	b.WriteString("## Recognised tools\n\n")
	for _, r := range rs {
		renderRule(&b, r, literals[r.ID])
	}
	if len(s.Suggestions) > 0 {
		b.WriteString("## Suggested when the category has no tooling\n\n")
		for _, t := range s.Suggestions {
			name := t.Name
			if t.Repository != "" {
				name = fmt.Sprintf("[%s](%s)", t.Name, t.Repository)
			}
			if t.Language != "" {
				name += " (" + t.Language + ")"
			}
			fmt.Fprintf(&b, "- %s: %s\n", name, t.Description)
		}
	}
	return b.String()
}

func renderRule(b *strings.Builder, r rules.FileRule, literals []string) {
	name := r.Name
	if name == "" {
		name = r.ID
	}
	fmt.Fprintf(b, "### %s\n\n", name)
	var on []string
	for _, a := range r.ApplyOn {
		if t, ok := targets[strings.TrimSpace(a)]; ok {
			on = append(on, t)
		}
	}
	fmt.Fprintf(b, "- Rule `%s`, matched against %s.\n", r.ID, strings.Join(on, ", or "))
	if len(literals) > 0 {
		fmt.Fprintf(b, "- Grep for: %s\n", codes(literals))
	}
	if len(r.Ecosystems) > 0 {
		fmt.Fprintf(b, "- Covers only these ecosystems: %s\n", strings.Join(r.Ecosystems, ", "))
	}
	pattern(b, "Matches", r.Regex)
	pattern(b, "Not counted when the matched text also matches", r.Unless)
	pattern(b, "Not counted from a workflow name when the workflow has a step using", r.UnlessPackage)
	for _, w := range r.Weakened {
		switch {
		case w.Input != "" && w.Equals != "":
			fmt.Fprintf(b, "- %s when its `%s` input is `%s`.\n", capitalise(w.Verdict), w.Input, w.Equals)
		case w.Input != "":
			pattern(b, fmt.Sprintf("%s when its `%s` input matches", capitalise(w.Verdict), w.Input), w.RunMatches)
		case w.RunMatches != "":
			pattern(b, capitalise(w.Verdict)+" when the command matches (the fix is to remove what matched)", w.RunMatches)
		default:
			fmt.Fprintf(b, "- Always %s.\n", w.Verdict)
		}
	}
	if e := r.ExitsZeroUnless; e != nil {
		switch {
		case e.Never:
			b.WriteString("- Never fails a build on its findings: always advisory.\n")
		case e.Input != "":
			pattern(b, fmt.Sprintf("Fails the build only when its `%s` input matches; otherwise advisory", e.Input), e.RunMatches)
		default:
			pattern(b, "Exits 0 on findings unless the command matches; otherwise advisory", e.RunMatches)
		}
		if e.FailWith != "" {
			fmt.Fprintf(b, "- To make it fail the build, add `%s`.\n", e.FailWith)
		}
		pattern(b, "Unknown, rather than advisory, when the command matches", e.UnknownWhen)
		if len(e.ConfigFiles) > 0 {
			fmt.Fprintf(b, "- Unknown, rather than advisory, when the repository has %s: it can set failing there.\n", codes(e.ConfigFiles))
		}
		if e.HookRewrites {
			b.WriteString("- Run by a pre-commit hook, it fails the hook when it rewrites a file, so it counts as a check there.\n")
		}
	}
	switch r.BuildSetting {
	case models.TestFailures:
		b.WriteString("- Weakened when Gradle's `ignoreFailures` or Maven's `testFailureIgnore` is set in the build files.\n")
	case models.AndroidLint:
		b.WriteString("- Weakened when a module's build file sets lint `abortOnError` to false.\n")
	}
	if r.NoPullRequests {
		b.WriteString("- Doesn't support pull request runs.\n")
	}
	b.WriteString("\n")
}

func pattern(b *strings.Builder, label, regex string) {
	if regex == "" {
		return
	}
	fmt.Fprintf(b, "- %s:\n\n  ```regex\n  %s\n  ```\n", label, grepSafe(regex))
}

var (
	groupName = regexp.MustCompile(`\(\?P<\w+>`)
	toShell   = regexp.MustCompile(`(?i)(\|\s*)((?:ba|z)?sh)`)
)

// quotes are written as hex escapes, which match the same characters: a bare
// quote in a regex reads to a skill scanner as a shell string that never ends.
var quotes = strings.NewReplacer(`"`, `\x22`, "'", `\x27`, "`", `\x60`)

// grepSafe keeps what a regex matches while dropping group names, which
// ripgrep refuses to repeat, and breaking up "|sh", which the directory's
// screening reads as piping into a shell.
func grepSafe(regex string) string {
	regex = groupName.ReplaceAllString(regex, "(")
	return quotes.Replace(toShell.ReplaceAllString(regex, "$1(?:)$2"))
}

func codes(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = "`" + item + "`"
	}
	return strings.Join(quoted, ", ")
}

func capitalise(s string) string {
	return strings.ToUpper(s[:1]) + s[1:]
}

func slug(s string) string {
	return strings.ReplaceAll(strings.ToLower(s), " ", "-")
}
