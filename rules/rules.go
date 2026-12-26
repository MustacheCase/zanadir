// Package rules loads the catalogue of rules that recognise each tool in CI configuration.
package rules

import (
	"embed"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/MustacheCase/zanadir/language"
	"github.com/MustacheCase/zanadir/models"
	"gopkg.in/yaml.v3" // added YAML import
)

//go:embed storage/*
var rulesFS embed.FS

// applyOn field selectors understood by the matcher.
const (
	FieldArtifactName = "Artifact.Name"
	FieldJobName      = "Job.Name"
	FieldJobPackage   = "Job.Package"
	FieldJobRun       = "Job.Run"
	// FieldJobEnv is a step's env:, one NAME=value line per variable.
	FieldJobEnv = "Job.Env"
)

// SupportedFields lists every selector matchesRule handles.
var SupportedFields = []string{FieldArtifactName, FieldJobName, FieldJobPackage, FieldJobRun, FieldJobEnv}

// FileRule is a rule as written in the catalogue or a config file.
type FileRule struct {
	ID string `yaml:"id"`
	// Name is the tool a report shows. Without it, the report shows the
	// regex's first non-empty "name" group, or else the text it matched.
	Name       string   `yaml:"name"`
	ApplyOn    []string `yaml:"applyOn"`
	Categories []string `yaml:"categories"`
	// Ecosystems limits SCA coverage to canonical language names; empty is unrestricted.
	Ecosystems []string `yaml:"ecosystems"`
	// Languages maps each name a --language flag can give to the detected
	// languages it analyses. A run naming none of the repository's is partial.
	Languages map[string][]string `yaml:"languages"`
	Regex     string              `yaml:"regex"`
	// Unless excludes a match: on Job.Run a command, such as a test runner
	// told to skip the tests, and on the other fields their whole text.
	Unless string `yaml:"unless"`
	// PreferExpansion lets another command rule in the category take over when
	// a wrapper's expansion shows what the step actually runs.
	PreferExpansion bool `yaml:"preferExpansion"`
	// UnlessPackage stops an Artifact.Name match in a workflow with a step
	// whose package matches it: the tool's own action shows what it does.
	UnlessPackage   string               `yaml:"unlessPackage"`
	Weakened        []FileWeakenedWhen   `yaml:"weakenedWhen"`
	ExitsZeroUnless *FileExitsZeroUnless `yaml:"exitsZeroUnless"`
	// NoPullRequests marks a tool that does not support pull request runs,
	// so fix never suggests one.
	NoPullRequests bool `yaml:"noPullRequests"`
	// BuildSetting names the build-file setting that stops this tool failing
	// the build, one of BuildSettings.
	BuildSetting string `yaml:"buildSetting"`
}

// FileExitsZeroUnless marks a tool that exits 0 on findings: its commands,
// or Input on a step matched by its package with no matching command, are
// advisory unless one matches RunMatches, and unknown if one may set it
// another way or the repository has a config file the tool reads. Setting Never
// declares that the tool never fails a build on findings.
type FileExitsZeroUnless struct {
	Never       bool     `yaml:"never"`
	RunMatches  string   `yaml:"runMatches"`
	Input       string   `yaml:"input"`
	UnknownWhen string   `yaml:"unknownWhen"`
	ConfigFiles []string `yaml:"configFiles"`
	// HookRewrites marks a formatter that rewrites files unless told to
	// check: run by a pre-commit hook it fails the hook, as if it checked.
	HookRewrites bool `yaml:"hookRewrites"`
	// FailWith is the flag, or the Input value, that fix tells a user to add;
	// RunMatches must match it. Only a flag is suggested for a command.
	FailWith string `yaml:"failWith"`
	// SeparateStep marks an Input that runs the check instead of the scan, so
	// it goes on a second step.
	SeparateStep bool `yaml:"separateStep"`
}

// FileWeakenedWhen is one way a tool can be configured so that it cannot
// protect anything. Deliberately only two shapes - a regex over the shell
// command, or a single action input compared to a value - so that this stays a
// narrow escape hatch for tool-specific flags rather than growing into an
// expression language inside YAML; exitsZeroUnless is its inverse. Everything that weakens any control,
// continue-on-error and the triggers, is handled generically in Go.
type FileWeakenedWhen struct {
	RunMatches string `yaml:"runMatches"`
	Input      string `yaml:"input"`
	Equals     string `yaml:"equals"`
	Verdict    string `yaml:"verdict"`
}

// WeakenedVerdicts are the verdicts a rule may assert. The list is repeated
// here rather than taken from the grading package, which imports the matcher,
// which imports this one; a test in grading keeps the two in step.
var WeakenedVerdicts = []string{"advisory", "partial"}

// BuildSettings are the build-file settings a rule may name.
var BuildSettings = []string{models.TestFailures, models.AndroidLint}

// FileRules is a rule file.
type FileRules struct {
	Rules []FileRule `yaml:"rules"`
}

// Collection indexes the compiled rules by category and by id.
type Collection struct {
	ByCategory map[string][]*Rule
	ByID       map[string]*Rule
	Skip       map[string]bool
}

// Rule is a compiled FileRule.
type Rule struct {
	ID         string
	Name       string
	ApplyOn    []string
	Categories []string
	Ecosystems []string
	Languages  map[string][]string
	Regex      *regexp.Regexp
	// Literals are strings one of which a match contains, lowercased.
	Literals       []string
	Unless         *regexp.Regexp
	UnlessPackage  *regexp.Regexp
	ExpansionRules []*Rule
	IsChecked      bool
	Weakened       []WeakenedWhen
	ExitsZero      *ExitsZeroUnless
	NoPullRequests bool
	BuildSetting   string
}

// ExitsZeroUnless is a compiled FileExitsZeroUnless.
type ExitsZeroUnless struct {
	Never        bool
	RunMatches   *regexp.Regexp
	Input        string
	UnknownWhen  *regexp.Regexp
	ConfigFiles  []string
	HookRewrites bool
	FailWith     string
	SeparateStep bool
}

// WeakenedWhen is a compiled FileWeakenedWhen.
type WeakenedWhen struct {
	RunMatches *regexp.Regexp
	Input      string
	Equals     string
	Verdict    string
}

// Tool names the tool a rule found in text, the field it matched.
func (r *Rule) Tool(text string) string {
	if r.Name != "" {
		return r.Name
	}
	match := r.Regex.FindStringSubmatch(text)
	if match == nil {
		return r.ID
	}
	found := match[0]
	for i, group := range r.Regex.SubexpNames() {
		if group == "name" && match[i] != "" {
			found = match[i]
			break
		}
	}
	if found = strings.Join(strings.Fields(found), " "); found == "" {
		return r.ID
	}
	if runes := []rune(found); len(runes) > maxToolName {
		found = string(runes[:maxToolName-1]) + "…"
	}
	return found
}

// maxToolName keeps a name taken from a long match, such as a custom rule's
// whole command line, to the width of a name.
const maxToolName = 40

// RuleService hands out the rules for a category.
type RuleService interface {
	GetCategoryRules(category models.CategoryTitle) []*Rule
}

type service struct {
	RulesCollection *Collection
}

func (s *service) GetCategoryRules(category models.CategoryTitle) []*Rule {
	return s.RulesCollection.ByCategory[string(category)]
}

func (s *service) convertRules(rules []FileRule) []*Rule {
	var convertedRules []*Rule
	for _, r := range rules {
		weakened := make([]WeakenedWhen, 0, len(r.Weakened))
		for _, w := range r.Weakened {
			check := WeakenedWhen{Input: w.Input, Equals: w.Equals, Verdict: w.Verdict}
			if w.RunMatches != "" {
				check.RunMatches = regexp.MustCompile(w.RunMatches)
			}
			weakened = append(weakened, check)
		}

		var exitsZero *ExitsZeroUnless
		if e := r.ExitsZeroUnless; e != nil {
			exitsZero = &ExitsZeroUnless{Never: e.Never, Input: e.Input, ConfigFiles: e.ConfigFiles, HookRewrites: e.HookRewrites, FailWith: e.FailWith, SeparateStep: e.SeparateStep}
			if e.RunMatches != "" {
				exitsZero.RunMatches = regexp.MustCompile(e.RunMatches)
			}
			if e.UnknownWhen != "" {
				exitsZero.UnknownWhen = regexp.MustCompile(e.UnknownWhen)
			}
		}

		var unless, unlessPackage *regexp.Regexp
		if r.Unless != "" {
			unless = regexp.MustCompile(r.Unless)
		}
		if r.UnlessPackage != "" {
			unlessPackage = regexp.MustCompile(r.UnlessPackage)
		}
		convertedRules = append(convertedRules, &Rule{
			ID:             r.ID,
			Name:           r.Name,
			ApplyOn:        r.ApplyOn,
			Categories:     r.Categories,
			Ecosystems:     slices.Clone(r.Ecosystems),
			Languages:      analysedLanguages(r.Languages),
			Regex:          regexp.MustCompile(r.Regex),
			Literals:       requiredLiterals(r.Regex),
			Unless:         unless,
			UnlessPackage:  unlessPackage,
			IsChecked:      false,
			Weakened:       weakened,
			ExitsZero:      exitsZero,
			NoPullRequests: r.NoPullRequests,
			BuildSetting:   r.BuildSetting,
		})
	}
	return convertedRules
}

// analysedLanguages keys a rule's languages as a lowercased flag reads them.
func analysedLanguages(file map[string][]string) map[string][]string {
	if len(file) == 0 {
		return nil
	}
	languages := make(map[string][]string, len(file))
	for name, analysed := range file {
		key := strings.ToLower(name)
		languages[key] = append(languages[key], analysed...)
	}
	return languages
}

// validateRules rejects unknown applyOn selectors, categories and ecosystems, which would
// otherwise leave the rule silently matching nothing.
func validateRules(fileRules []FileRule) error {
	supported := make(map[string]bool, len(SupportedFields))
	for _, f := range SupportedFields {
		supported[f] = true
	}
	knownCategory := make(map[string]bool, len(models.CategoryTitles))
	for _, c := range models.CategoryTitles {
		knownCategory[string(c)] = true
	}

	knownEcosystems := language.Names()
	for _, r := range fileRules {
		for _, field := range r.ApplyOn {
			if !supported[field] {
				return fmt.Errorf("rule %q: unknown applyOn field %q, expected one of %s",
					r.ID, field, strings.Join(SupportedFields, ", "))
			}
		}
		for _, category := range r.Categories {
			if !knownCategory[category] {
				return fmt.Errorf("rule %q: unknown category %q", r.ID, category)
			}
		}
		for _, ecosystem := range r.Ecosystems {
			if !slices.Contains(knownEcosystems, ecosystem) {
				return fmt.Errorf("rule %q: unknown ecosystem %q, expected one of %s", r.ID, ecosystem, strings.Join(knownEcosystems, ", "))
			}
		}
		for name, languages := range r.Languages {
			for _, analysed := range languages {
				if !slices.Contains(knownEcosystems, analysed) {
					return fmt.Errorf("rule %q: --language %s analyses unknown language %q, expected one of %s", r.ID, name, analysed, strings.Join(knownEcosystems, ", "))
				}
			}
		}
		if r.BuildSetting != "" && (!slices.Contains(BuildSettings, r.BuildSetting) || !slices.Contains(r.ApplyOn, FieldJobRun)) {
			return fmt.Errorf("rule %q: buildSetting %q needs %s in applyOn and one of %s",
				r.ID, r.BuildSetting, FieldJobRun, strings.Join(BuildSettings, ", "))
		}
		if err := validateUnless(r); err != nil {
			return err
		}
		if err := validateWeakened(r); err != nil {
			return err
		}
		if err := validateExitsZero(r); err != nil {
			return err
		}
	}
	return nil
}

func validateExitsZero(r FileRule) error {
	e := r.ExitsZeroUnless
	if e == nil {
		return nil
	}
	if e.Never {
		if !slices.Contains(r.ApplyOn, FieldJobRun) && !slices.Contains(r.ApplyOn, FieldJobPackage) {
			return fmt.Errorf("rule %q: exitsZeroUnless never needs %s or %s in applyOn", r.ID, FieldJobRun, FieldJobPackage)
		}
		if e.RunMatches != "" || e.Input != "" || e.UnknownWhen != "" || len(e.ConfigFiles) > 0 || e.HookRewrites || e.FailWith != "" {
			return fmt.Errorf("rule %q: exitsZeroUnless never cannot be set with runMatches, input, unknownWhen, configFiles, hookRewrites or failWith", r.ID)
		}
	} else {
		if e.Input != "" && !slices.Contains(r.ApplyOn, FieldJobPackage) {
			return fmt.Errorf("rule %q: exitsZeroUnless input needs %s in applyOn", r.ID, FieldJobPackage)
		}
		if e.Input == "" && !slices.Contains(r.ApplyOn, FieldJobRun) {
			return fmt.Errorf("rule %q: exitsZeroUnless reads commands, so applyOn needs %s", r.ID, FieldJobRun)
		}
		if e.RunMatches == "" {
			return fmt.Errorf("rule %q: exitsZeroUnless needs runMatches", r.ID)
		}
	}
	for _, pattern := range []string{e.RunMatches, e.UnknownWhen} {
		if pattern == "" {
			continue
		}
		if _, err := regexp.Compile(pattern); err != nil {
			return fmt.Errorf("rule %q: exitsZeroUnless %q: %w", r.ID, pattern, err)
		}
	}
	if e.SeparateStep && (e.Input == "" || e.FailWith == "") {
		return fmt.Errorf("rule %q: exitsZeroUnless separateStep needs input and failWith", r.ID)
	}
	if e.FailWith != "" && !regexp.MustCompile(e.RunMatches).MatchString(e.FailWith) {
		return fmt.Errorf("rule %q: exitsZeroUnless failWith %q does not match runMatches, so adding it would not make the tool fail", r.ID, e.FailWith)
	}
	for _, name := range e.ConfigFiles {
		if !filepath.IsLocal(name) {
			return fmt.Errorf("rule %q: exitsZeroUnless config file %q is not a path inside the repository", r.ID, name)
		}
	}
	return nil
}

func validateUnless(r FileRule) error {
	if r.Unless != "" {
		if _, err := regexp.Compile(r.Unless); err != nil {
			return fmt.Errorf("rule %q: unless %q: %w", r.ID, r.Unless, err)
		}
	}
	if r.UnlessPackage == "" {
		return nil
	}
	if !slices.Contains(r.ApplyOn, FieldArtifactName) {
		return fmt.Errorf("rule %q: unlessPackage only qualifies an %s match", r.ID, FieldArtifactName)
	}
	if _, err := regexp.Compile(r.UnlessPackage); err != nil {
		return fmt.Errorf("rule %q: unlessPackage %q: %w", r.ID, r.UnlessPackage, err)
	}
	return nil
}

// validateWeakened rejects a check that would silently do nothing, and
// compiles its regex here so a typo is an error at startup rather than a panic
// from MustCompile.
func validateWeakened(r FileRule) error {
	allowed := make(map[string]bool, len(WeakenedVerdicts))
	for _, v := range WeakenedVerdicts {
		allowed[v] = true
	}

	for _, w := range r.Weakened {
		switch {
		case w.RunMatches == "" && w.Input == "":
			return fmt.Errorf("rule %q: a weakenedWhen needs runMatches or input", r.ID)
		case w.RunMatches != "" && w.Input != "":
			return fmt.Errorf("rule %q: a weakenedWhen takes runMatches or input, not both", r.ID)
		case w.Input != "" && w.Equals == "":
			return fmt.Errorf("rule %q: weakenedWhen input %q needs equals", r.ID, w.Input)
		case !allowed[w.Verdict]:
			return fmt.Errorf("rule %q: weakenedWhen verdict %q, expected one of %s",
				r.ID, w.Verdict, strings.Join(WeakenedVerdicts, ", "))
		}
		if w.RunMatches != "" {
			if _, err := regexp.Compile(w.RunMatches); err != nil {
				return fmt.Errorf("rule %q: weakenedWhen runMatches %q: %w", r.ID, w.RunMatches, err)
			}
		}
	}
	return nil
}

func (s *service) createRulesCollection(custom []FileRule) (*Collection, error) {
	rules, err := readEmbeddedRules()
	if err != nil {
		return nil, err
	}
	custom, err = prepareCustom(rules, custom)
	if err != nil {
		return nil, err
	}
	rules = append(rules, custom...)

	if err := validateRules(rules); err != nil {
		return nil, err
	}

	convertedRules := s.convertRules(rules)
	categoryMap := make(map[string][]*Rule)
	idMap := make(map[string]*Rule)

	for _, r := range convertedRules {
		idMap[r.ID] = r
		for _, category := range r.Categories {
			categoryMap[category] = append(categoryMap[category], r)
		}
	}
	for i, definition := range rules {
		if !definition.PreferExpansion {
			continue
		}
		rule := convertedRules[i]
		for j, candidate := range convertedRules {
			if rules[j].PreferExpansion || !slices.Contains(candidate.ApplyOn, FieldJobRun) {
				continue
			}
			if slices.ContainsFunc(candidate.Categories, func(c string) bool { return slices.Contains(rule.Categories, c) }) {
				rule.ExpansionRules = append(rule.ExpansionRules, candidate)
			}
		}
	}

	return &Collection{
		ByCategory: categoryMap,
		ByID:       idMap,
	}, nil
}

func readEmbeddedRules() ([]FileRule, error) {
	entries, err := rulesFS.ReadDir("storage")
	if err != nil {
		return nil, err
	}

	var rules []FileRule
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := rulesFS.ReadFile("storage/" + entry.Name())
		if err != nil {
			return nil, err
		}
		var fileRules FileRules
		if err := yaml.Unmarshal(data, &fileRules); err != nil {
			return nil, err
		}
		rules = append(rules, fileRules.Rules...)
	}
	return rules, nil
}

// prepareCustom checks rules supplied by the user, which unlike the embedded
// ones have not been through a test run, and canonicalises their categories.
func prepareCustom(embedded, custom []FileRule) ([]FileRule, error) {
	seen := make(map[string]bool, len(embedded)+len(custom))
	for _, r := range embedded {
		seen[r.ID] = true
	}

	prepared := make([]FileRule, 0, len(custom))
	for _, r := range custom {
		switch {
		case r.ID == "":
			return nil, fmt.Errorf("custom rule with regex %q: needs an id", r.Regex)
		case seen[r.ID]:
			return nil, fmt.Errorf("custom rule %q: id is already taken", r.ID)
		case r.Regex == "":
			return nil, fmt.Errorf("custom rule %q: needs a regex", r.ID)
		case len(r.ApplyOn) == 0:
			return nil, fmt.Errorf("custom rule %q: needs applyOn, one or more of %s", r.ID, strings.Join(SupportedFields, ", "))
		case len(r.Categories) == 0:
			return nil, fmt.Errorf("custom rule %q: needs at least one category", r.ID)
		}
		seen[r.ID] = true

		if _, err := regexp.Compile(r.Regex); err != nil {
			return nil, fmt.Errorf("custom rule %q: regex %q: %w", r.ID, r.Regex, err)
		}
		categories := make([]string, 0, len(r.Categories))
		for _, c := range r.Categories {
			title, ok := models.ResolveCategory(c)
			if !ok {
				return nil, fmt.Errorf("custom rule %q: unknown category %q", r.ID, c)
			}
			categories = append(categories, string(title))
		}
		r.Categories = categories
		prepared = append(prepared, r)
	}
	return prepared, nil
}

// NewRulesService loads the embedded catalogue plus any custom rules, which
// add to it and never replace an embedded rule.
func NewRulesService(custom ...FileRule) (RuleService, error) {
	s := &service{}
	collection, err := s.createRulesCollection(custom)
	if err != nil {
		return nil, err
	}
	s.RulesCollection = collection

	return s, nil
}
