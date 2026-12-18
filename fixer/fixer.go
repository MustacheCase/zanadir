// Package fixer renders CI configuration snippets for the categories a scan reports as uncovered.
package fixer

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/MustacheCase/zanadir/internal/repofs"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/parser"
	"github.com/MustacheCase/zanadir/suggester"
	"github.com/MustacheCase/zanadir/utils"
	"gopkg.in/yaml.v3"
)

//go:embed templates.yaml
var templatesFS embed.FS

// Template is one tool's CI configuration snippet for one platform.
type Template struct {
	Tool     string `yaml:"tool"`
	Platform string `yaml:"platform"`
	Step     string `yaml:"step"`
	// Category scopes a template to one category. A tool that covers several
	// categories needs a different step for each; without this, the first
	// template for the tool wins and the generated fix does not do what the
	// category asks for.
	Category string `yaml:"category"`
	// Requires lists files at the repository root, any one of which the step
	// needs; Missing says why it cannot run without them.
	Requires []string `yaml:"requires"`
	Missing  string   `yaml:"missing"`
}

type templateFile struct {
	Templates []Template `yaml:"templates"`
}

// Snippet is one ready-to-paste block for an uncovered category.
type Snippet struct {
	Category   string
	Tool       string
	Repository string
	Step       string
	// Why says what the snippet adds; empty is an uncovered category.
	Why string
}

// Gap is an uncovered category with no snippet that fits the repository.
type Gap struct {
	Category string
	Reason   string
}

// Repair is the change that makes a weakened control enforcing, empty when
// there is no one-line repair, in which case Reason may say what is wrong.
type Repair struct {
	Category, Verdict, Location string
	Change, Reason              string
}

// Plan is a snippet for each uncovered category fix can fill, the reason
// for each it cannot, and a repair for each weakened category.
type Plan struct {
	Snippets []Snippet
	Gaps     []Gap
	Repairs  []Repair
}

// Fixer turns uncovered categories into CI configuration snippets for a platform.
type Fixer interface {
	Plan(suggestions []*suggester.CategorySuggestion, platform, dir string, languages []string) Plan
	// Snippet is the snippet for one category of the catalogue, or nil.
	Snippet(category, platform, dir string, languages []string) *Snippet
}

type service struct {
	byToolPlatform map[string]Template
	catalogue      []suggester.CategorySuggestion
}

func (s *service) Snippet(category, platform, dir string, languages []string) *Snippet {
	i := slices.IndexFunc(s.catalogue, func(c suggester.CategorySuggestion) bool { return c.ID == category })
	if i < 0 {
		return nil
	}
	snippet, _ := s.pick(&s.catalogue[i], platform, dir, len(languages) > 0)
	return snippet
}

func key(tool, platform string) string {
	return strings.ToLower(tool) + "\x00" + strings.ToLower(platform)
}

func categoryKey(tool, platform, category string) string {
	return key(tool, platform) + "\x00" + strings.ToLower(category)
}

// Plan picks, for each uncovered category, the first suggested tool with a
// template for this platform whose required files dir has. A category with
// none is reported as a gap rather than guessed at. With no languages
// detected, a tool for one language is not picked: it would be a guess.
func (s *service) Plan(suggestions []*suggester.CategorySuggestion, platform, dir string, languages []string) Plan {
	var plan Plan
	for _, category := range suggestions {
		if snippet, gap := s.pick(category, platform, dir, len(languages) > 0); snippet != nil {
			plan.Snippets = append(plan.Snippets, *snippet)
		} else {
			plan.Gaps = append(plan.Gaps, gap)
		}
	}
	return plan
}

func (s *service) pick(category *suggester.CategorySuggestion, platform, dir string, languageKnown bool) (*Snippet, Gap) {
	var unmet string
	var guessed bool
	names := make([]string, 0, len(category.Suggestions))
	for _, tool := range category.Suggestions {
		names = append(names, tool.Name)
		tmpl, ok := s.byToolPlatform[categoryKey(tool.Name, platform, category.ID)]
		if !ok {
			tmpl, ok = s.byToolPlatform[key(tool.Name, platform)]
		}
		if !ok {
			continue
		}
		if !languageKnown && tool.Language != "" {
			guessed = true
			continue
		}
		if len(tmpl.Requires) > 0 && !slices.ContainsFunc(tmpl.Requires, func(f string) bool { return repofs.Exists(dir, filepath.Join(dir, f)) }) {
			if unmet == "" {
				unmet = fmt.Sprintf("%s. If it does not apply here, exclude it with -e %q.", tmpl.Missing, category.ID)
			}
			continue
		}
		return &Snippet{
			Category:   category.Name,
			Tool:       tool.Name,
			Repository: tool.Repository,
			Step:       strings.TrimRight(tmpl.Step, "\n"),
		}, Gap{}
	}
	if unmet != "" {
		return nil, Gap{Category: category.Name, Reason: unmet}
	}
	if guessed {
		return nil, Gap{Category: category.Name, Reason: "could not tell the repository's language; add a manifest or pick one of: " + strings.Join(names, ", ") + "."}
	}
	reason := "no ready-made snippet for this repository"
	if len(names) > 0 {
		reason += "; suggested tools: " + strings.Join(names, ", ")
	}
	return nil, Gap{Category: category.Name, Reason: reason + "."}
}

func readTemplates() ([]Template, error) {
	data, err := templatesFS.ReadFile("templates.yaml")
	if err != nil {
		return nil, fmt.Errorf("failed to read templates: %w", err)
	}
	var file templateFile
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("failed to parse templates: %w", err)
	}
	return file.Templates, nil
}

// validate rejects a template whose tool is not in the catalogue. The same
// silent key mismatch has bitten this project in category ids, applyOn
// selectors and Job.Name, so it fails loudly here instead.
func validate(templates []Template, catalogue []suggester.CategorySuggestion) error {
	known := make(map[string]bool)
	for _, category := range catalogue {
		for _, tool := range category.Suggestions {
			known[strings.ToLower(tool.Name)] = true
		}
	}

	var unknown []string
	for _, t := range templates {
		if t.Tool == "" || t.Step == "" {
			return fmt.Errorf("template for %q is missing a tool name or step", t.Tool)
		}
		if _, ok := parser.Lookup(t.Platform); !ok {
			return fmt.Errorf("template for %q has unknown platform %q", t.Tool, t.Platform)
		}
		if t.Category != "" {
			if _, ok := models.ResolveCategory(t.Category); !ok {
				return fmt.Errorf("template for %q has unknown category %q", t.Tool, t.Category)
			}
		}
		if len(t.Requires) > 0 && t.Missing == "" {
			return fmt.Errorf("template for %q requires files but does not say why", t.Tool)
		}
		if !known[strings.ToLower(t.Tool)] {
			unknown = append(unknown, t.Tool)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf("templates reference tools absent from suggestions.yaml: %s",
			strings.Join(unknown, ", "))
	}
	return nil
}

// NewFixService returns a Fixer backed by the embedded templates.
func NewFixService() (Fixer, error) {
	templates, err := readTemplates()
	if err != nil {
		return nil, err
	}
	catalogue, err := suggester.Catalogue()
	if err != nil {
		return nil, err
	}
	if err := validate(templates, catalogue); err != nil {
		return nil, err
	}

	byToolPlatform := make(map[string]Template, len(templates))
	for _, t := range templates {
		if t.Category != "" {
			byToolPlatform[categoryKey(t.Tool, t.Platform, t.Category)] = t
			continue
		}
		byToolPlatform[key(t.Tool, t.Platform)] = t
	}
	return &service{byToolPlatform: byToolPlatform, catalogue: catalogue}, nil
}

// Render writes the snippets as copy-paste blocks, then the repairs, then the gaps.
func Render(w io.Writer, plan Plan, platform parser.Platform) error {
	if len(plan.Snippets) == 0 && len(plan.Gaps) == 0 && len(plan.Repairs) == 0 {
		_, err := fmt.Fprintln(w, "Nothing to fix: every category is covered and can fail the build.")
		return err
	}

	for i, s := range plan.Snippets {
		if i > 0 {
			if _, err := fmt.Fprintln(w); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(w, "%s %s. Add to %s:\n\n", s.Category, cmp.Or(s.Why, "is not covered"), platform.Target); err != nil {
			return err
		}
		for _, line := range strings.Split(s.Step, "\n") {
			if _, err := fmt.Fprintf(w, "  %s\n", line); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(w, "\n  %s\n", s.Repository); err != nil {
			return err
		}
	}
	if len(plan.Snippets) > 0 && len(plan.Repairs)+len(plan.Gaps) > 0 {
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
	}
	if err := RenderRepairs(w, plan.Repairs); err != nil {
		return err
	}
	if len(plan.Repairs) > 0 && len(plan.Gaps) > 0 {
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
	}
	return RenderGaps(w, plan.Gaps)
}

// RenderRepairs writes each weakened category with the change that makes it
// enforcing, or why it is weakened when there is no one-line change.
func RenderRepairs(w io.Writer, repairs []Repair) error {
	if len(repairs) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(w, "Covered, but cannot fully fail the build:"); err != nil {
		return err
	}
	for _, r := range repairs {
		where := r.Verdict
		if r.Location != "" {
			where += ", " + r.Location
		}
		change := r.Change
		if change == "" {
			change = "no one-line repair"
			if r.Reason != "" {
				change = r.Reason + "; " + change
			}
		}
		if _, err := fmt.Fprintf(w, "  %s (%s): %s.\n", r.Category, utils.Printable(where), utils.Printable(change)); err != nil {
			return err
		}
	}
	return nil
}

// RenderGaps writes the uncovered categories fix has no snippet for.
func RenderGaps(w io.Writer, gaps []Gap) error {
	if len(gaps) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(w, "Not covered, with no snippet that fits:"); err != nil {
		return err
	}
	for _, g := range gaps {
		if _, err := fmt.Fprintf(w, "  %s: %s\n", g.Category, g.Reason); err != nil {
			return err
		}
	}
	return nil
}

const (
	generatedMarker   = "# Generated by zanadir fix --write"
	generatedWorkflow = ".github/workflows/zanadir-suggested.yml"
)

// Workflow renders the snippets as a standalone GitHub Actions workflow.
func Workflow(plan Plan) string {
	var b strings.Builder
	b.WriteString(generatedMarker + "\n")
	b.WriteString("# Regenerate with the same command; this file is overwritten.\n")
	b.WriteString("#\n")
	b.WriteString("# This is a standalone workflow, so it repeats checkout and runs as its own\n")
	b.WriteString("# job: slower and noisier in the checks list than adding these steps to a\n")
	b.WriteString("# job you already have. That is the price of not editing your workflows.\n")
	if len(plan.Gaps) > 0 {
		b.WriteString("#\n# Not included:\n")
		for _, g := range plan.Gaps {
			fmt.Fprintf(&b, "# - %s: %s\n", g.Category, g.Reason)
		}
	}
	b.WriteString("\nname: zanadir-suggested\n\non:\n  push:\n    branches: [main]\n  pull_request:\n")
	b.WriteString("\npermissions:\n  contents: read\n")
	b.WriteString("\njobs:\n  suggested:\n    runs-on: ubuntu-latest\n    steps:\n")
	// Without persist-credentials: false, zizmor reports the checkout as
	// leaving the token on disk.
	b.WriteString("      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          persist-credentials: false\n")

	for _, s := range plan.Snippets {
		fmt.Fprintf(&b, "\n      # %s\n", s.Category)
		for _, line := range strings.Split(strings.TrimRight(s.Step, "\n"), "\n") {
			if line == "" {
				b.WriteString("\n")
				continue
			}
			fmt.Fprintf(&b, "      %s\n", line)
		}
	}
	return b.String()
}

// WriteWorkflow writes the standalone workflow, refusing to overwrite a file
// zanadir did not generate.
func WriteWorkflow(dir string, plan Plan) (string, error) {
	path := filepath.Join(dir, filepath.FromSlash(generatedWorkflow))

	existing, err := repofs.ReadFile(dir, path)
	switch {
	case err == nil && !strings.HasPrefix(string(existing), generatedMarker):
		return "", fmt.Errorf("refusing to overwrite %s: it was not generated by zanadir", generatedWorkflow)
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("failed to read %s: %w", generatedWorkflow, err)
	}

	if err := repofs.WriteFile(dir, path, []byte(Workflow(plan)), 0o644); err != nil {
		return "", fmt.Errorf("failed to write %s: %w", generatedWorkflow, err)
	}
	return generatedWorkflow, nil
}

// IsGeneratedWorkflow reports whether a path is the workflow fix --write
// produces. Counting it as coverage would make each regeneration delete the
// steps the previous one added.
func IsGeneratedWorkflow(location string) bool {
	return filepath.Base(location) == filepath.Base(generatedWorkflow)
}
