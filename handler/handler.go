// Package handler runs a scan end to end: parse, match, grade, suggest and report.
package handler

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/MustacheCase/zanadir/applicability"
	"github.com/MustacheCase/zanadir/baseline"
	"github.com/MustacheCase/zanadir/buildfile"
	"github.com/MustacheCase/zanadir/config"
	"github.com/MustacheCase/zanadir/fixer"
	"github.com/MustacheCase/zanadir/gate"
	"github.com/MustacheCase/zanadir/grading"
	"github.com/MustacheCase/zanadir/language"
	"github.com/MustacheCase/zanadir/lockfile"
	"github.com/MustacheCase/zanadir/logger"
	"github.com/MustacheCase/zanadir/matcher"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/output"
	"github.com/MustacheCase/zanadir/parser"
	"github.com/MustacheCase/zanadir/remote"
	"github.com/MustacheCase/zanadir/rules"
	"github.com/MustacheCase/zanadir/scanner"
	"github.com/MustacheCase/zanadir/score"
	"github.com/MustacheCase/zanadir/suggester"
	"github.com/MustacheCase/zanadir/utils"
)

// debugFunc logs a step of the scan when --debug is on and does nothing
// otherwise.
type debugFunc func(format string, v ...interface{})

func newDebug(cfg *config.Config) debugFunc {
	if cfg.Debug {
		return logger.GetLogger().Info
	}
	return func(string, ...interface{}) {}
}

// stderr is where warnings go, keeping them out of a JSON or SARIF report.
var stderr io.Writer = os.Stderr

// Handler runs scans with its services.
type Handler struct {
	RulesService      rules.RuleService
	ScanService       scanner.Scanner
	MatchService      matcher.Matcher
	SuggestionService suggester.Suggester
	OutputService     output.Output
}

// repoRelative turns a scanned path into one a report can point at. A path
// outside the scan directory yields nothing: worse than no location.
func repoRelative(dir, path string) string {
	if path == "" {
		return ""
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(rel)
}

// sarifAnchor returns a repo-relative file for SARIF results to point at when
// a finding has no location of its own, since code scanning rejects a result
// without one: a CI file zanadir read, else the README, else the first file.
func sarifAnchor(dir string, artifacts []*models.Artifact) string {
	for _, a := range artifacts {
		if a == nil || a.Skipped != "" {
			continue
		}
		if rel := repoRelative(dir, a.Location); rel != "" {
			return rel
		}
	}
	entries, _ := os.ReadDir(dir)
	var first string
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		if strings.HasPrefix(strings.ToUpper(entry.Name()), "README") {
			return entry.Name()
		}
		first = cmp.Or(first, entry.Name())
	}
	return first
}

// toolConfigs reports which of the config files that rules name are in dir.
func toolConfigs(dir string, service rules.RuleService) map[string]bool {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()

	found := make(map[string]bool)
	for _, category := range models.CategoryTitles {
		for _, rule := range service.GetCategoryRules(category) {
			if rule.ExitsZero == nil {
				continue
			}
			for _, name := range rule.ExitsZero.ConfigFiles {
				if _, err := root.Lstat(name); err == nil {
					found[name] = true
				}
			}
		}
	}
	return found
}

// graded lists the covered categories with their tools, and those whose
// tooling cannot fully protect the repository. An excluded category is left
// out: the operator has said it does not apply, and grading it anyway would
// argue with them.
func graded(excluded []string, dir string, languages []string, findings []*matcher.Finding, merge *grading.Merge, debugf debugFunc) ([]output.Weakness, []output.Coverage) {
	skip := make(map[string]bool, len(excluded))
	for _, category := range excluded {
		skip[category] = true
	}

	assessments := grading.ByCategory(findings, merge)
	if sca, covered := assessments[string(models.SCA)]; covered {
		sca = grading.Unaudited(sca, lockfile.UV, lockfile.Unauditable(dir))
		sca = grading.Unaudited(sca, lockfile.NPM, lockfile.UnauditableNPM(dir))
		assessments[string(models.SCA)] = grading.UncoveredEcosystems(sca, languages)
	}
	list := make([]output.Weakness, 0, len(assessments))
	var covered []output.Coverage
	for _, title := range models.CategoryTitles {
		category := string(title)
		if assessment, found := assessments[category]; found && !skip[category] {
			covered = append(covered, coverage(category, assessment, dir))
		}
	}
	for category, assessment := range assessments {
		debugf("Category %s is %s", category, assessment.Verdict)
		if skip[category] || !grading.Weakened(assessment.Verdict) {
			continue
		}
		list = append(list, output.Weakness{
			Category: category,
			Verdict:  string(assessment.Verdict),
			Location: utils.Printable(repoRelative(dir, assessment.Location)),
			Reason:   utils.Printable(assessment.Reason),
			Repair:   utils.Printable(assessment.Repair),
			AddTool:  assessment.AddTool,
		})
	}

	// Map iteration order is random and a report has to be stable.
	sort.Slice(list, func(i, j int) bool { return list[i].Category < list[j].Category })
	return list, covered
}

func coverage(category string, assessment grading.Assessment, dir string) output.Coverage {
	tools := make([]output.Tool, 0, len(assessment.Tools))
	for _, tool := range assessment.Tools {
		var locations []string
		for _, location := range tool.Locations {
			if rel := utils.Printable(repoRelative(dir, location)); rel != "" && !slices.Contains(locations, rel) {
				locations = append(locations, rel)
			}
		}
		tools = append(tools, output.Tool{Name: utils.Printable(tool.Name), Verdict: string(tool.Verdict), Locations: locations})
	}
	return output.Coverage{Category: category, Verdict: string(assessment.Verdict), Tools: tools}
}

// scanResult is one run of the pipeline.
type scanResult struct {
	suggestions   []*suggester.CategorySuggestion
	artifacts     []*models.Artifact
	weaknesses    []output.Weakness
	notApplicable []string
	covered       []output.Coverage
	platforms     []string
	languages     []string
	gate          *gate.Gate
	// dir, findings and merge let a comparison grade each step.
	dir      string
	findings []*matcher.Finding
	merge    *grading.Merge
	// skipped is every category left out of the score: excluded by the
	// operator or not applicable to the repository.
	skipped []string
}

// analyse runs the scan pipeline: it reads the CI configuration, matches it
// against the rules, and grades what it finds.
func (h *Handler) analyse(cfg *config.Config, debugf debugFunc, ignore func(string) bool) (*scanResult, error) {
	artifacts, err := h.ScanService.Scan(cfg.Dir)
	if err != nil {
		debugf("Scan error: %v", err)
		return nil, err
	}
	debugf("Found %d artifacts", len(artifacts))
	for _, a := range artifacts {
		if a != nil && a.Skipped != "" {
			_, _ = fmt.Fprintf(stderr, "Warning: skipped %s: %s\n", utils.Printable(repoRelative(cfg.Dir, a.Location)), utils.Printable(a.Skipped))
		}
	}

	if ignore != nil {
		kept := artifacts[:0]
		for _, a := range artifacts {
			if a != nil && ignore(a.Location) {
				debugf("Ignoring %s", a.Location)
				continue
			}
			kept = append(kept, a)
		}
		artifacts = kept
	}

	var findings []*matcher.Finding
	for _, c := range models.CategoryTitles {
		categoryRules := h.RulesService.GetCategoryRules(c)
		findings = append(findings, h.MatchService.Match(artifacts, categoryRules)...)
	}
	debugf("Total findings: %d", len(findings))

	// Suggestions and fix use every detected language; grading reports what
	// the manifests declare, so it never sees the source file fallback.
	languages, manifests := language.Detect(cfg.Dir), language.Manifests(cfg.Dir)
	debugf("Detected languages: %v", languages)

	// A category the operator excluded is out of the report already.
	notApplicable := slices.DeleteFunc(applicability.NotApplicable(cfg.Dir, ignore), func(category string) bool {
		return slices.Contains(cfg.ExcludedCategories, category)
	})
	debugf("Not applicable: %v", notApplicable)

	// A category with nothing to scan is skipped exactly as an operator-
	// excluded one is, and leaves the score's denominator the same way.
	skipped := append(append([]string{}, cfg.ExcludedCategories...), notApplicable...)

	platforms := parser.Found(cfg.Dir)
	suggestions := h.SuggestionService.FindSuggestions(findings, skipped, languages, platforms)
	debugf("Total suggestions: %d", len(suggestions))

	merge := mergeGate(cfg, artifacts)
	var waits *grading.Merge
	defaultBranch := gate.DefaultBranch(cfg.Dir)
	if merge != nil {
		waits, defaultBranch = &grading.Merge{Required: merge.Blocks, Scanned: merge.Scans}, cmp.Or(merge.Branch, defaultBranch)
	}
	debugf("Default branch: %q", defaultBranch)
	configs := toolConfigs(cfg.Dir, h.RulesService)
	builds := buildfile.New(cfg.Dir, ignore)
	for _, a := range artifacts {
		a.DefaultBranch, a.ToolConfigs, a.Languages, a.BuildFiles = defaultBranch, configs, manifests, builds
	}
	// Suggestions follow every language; dependency scanning only those with dependencies.
	weaknesses, covered := graded(skipped, cfg.Dir, language.WithDependencies(cfg.Dir), findings, waits, debugf)
	debugf("Weakened categories: %d", len(weaknesses))

	return &scanResult{
		suggestions:   suggestions,
		artifacts:     artifacts,
		weaknesses:    weaknesses,
		notApplicable: notApplicable,
		covered:       covered,
		platforms:     platforms,
		languages:     languages,
		gate:          merge,
		dir:           cfg.Dir,
		findings:      findings,
		merge:         waits,
		skipped:       skipped,
	}, nil
}

// readGate is gate.Read, replaced in tests.
var readGate = gate.Read

// mergeGate reads what a merge into the default branch waits for when asked
// to. A scan goes on without it rather than fail on a network error.
func mergeGate(cfg *config.Config, artifacts []*models.Artifact) *gate.Gate {
	if !cfg.RequiredChecks {
		return nil
	}
	repo, err := gate.Origin(cfg.Dir)
	if cfg.Repo != nil {
		repo, err = *cfg.Repo, nil
	}
	var merge *gate.Gate
	if err == nil {
		merge, err = readGate(repo, remote.Token())
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "Warning: --required-checks could not read the merge settings (%v); grading without them\n", err)
		return nil
	}
	var jobs []*models.Job
	for _, a := range artifacts {
		for _, job := range a.Jobs {
			if job.Check != "" {
				jobs = append(jobs, job)
			}
		}
	}
	merge.Unproduced(jobs)
	return merge
}

// Fix prints ready-to-paste CI configuration for the uncovered categories.
func (h *Handler) Fix(cfg *config.Config, w io.Writer) error {
	debugf := newDebug(cfg)
	result, err := h.analyse(cfg, debugf, fixer.IsGeneratedWorkflow)
	if err != nil {
		return err
	}
	suggestions := result.suggestions

	fixService, err := fixer.NewFixService()
	if err != nil {
		return err
	}

	platform := parser.Detect(cfg.Dir)
	debugf("Detected platform: %s", platform.ID)

	plan := fixService.Plan(suggestions, platform.ID, cfg.Dir, result.languages)
	for _, weakness := range result.weaknesses {
		if weakness.AddTool {
			if snippet := botOnlySnippet(fixService, weakness.Category, result, platform.ID, cfg.Dir); snippet != nil {
				plan.Snippets = append(plan.Snippets, *snippet)
				continue
			}
		}
		plan.Repairs = append(plan.Repairs, fixer.Repair{
			Category: weakness.Category, Verdict: weakness.Verdict, Location: weakness.Location,
			Change: weakness.Repair, Reason: weakness.Reason,
		})
	}

	if !cfg.Write {
		return fixer.Render(w, plan, platform)
	}

	if platform.ID != parser.GitHub {
		return fmt.Errorf("--write generates a GitHub Actions workflow; %s is not supported yet, run without --write to print the snippets", platform.ID)
	}
	if len(plan.Snippets) == 0 {
		if _, err := fmt.Fprintln(w, "Nothing to write: no uncovered category has a snippet that fits."); err != nil {
			return err
		}
		return renderUnwritten(w, plan)
	}

	path, err := fixer.WriteWorkflow(cfg.Dir, plan)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Wrote %s (%d categories).\nIt runs as its own job, so it repeats checkout and adds a check to pull requests.\n", path, len(plan.Snippets)); err != nil {
		return err
	}
	return renderUnwritten(w, plan)
}

// botOnlySnippet is a snippet for a category only a dependency bot covers: a
// scanner that runs on pull requests, which the bot is not.
func botOnlySnippet(fixService fixer.Fixer, category string, result *scanResult, platform, dir string) *fixer.Snippet {
	snippet := fixService.Snippet(category, platform, dir, result.languages)
	if snippet == nil {
		return nil
	}
	var bots []string
	for _, c := range result.covered {
		if c.Category == category {
			for _, tool := range c.Tools {
				bots = append(bots, tool.Name)
			}
		}
	}
	snippet.Why = fmt.Sprintf("is covered only by %s, which cannot block a merge", strings.Join(bots, " and "))
	return snippet
}

// renderUnwritten prints what --write leaves to the user: repairs to existing
// workflows, which it never edits, and the gaps.
func renderUnwritten(w io.Writer, plan fixer.Plan) error {
	if err := fixer.RenderRepairs(w, plan.Repairs); err != nil {
		return err
	}
	return fixer.RenderGaps(w, plan.Gaps)
}

// Execute scans the repository, reports the result, and fails when
// enforcement asks it to.
func (h *Handler) Execute(cfg *config.Config) error {
	for _, category := range cfg.FailOn {
		if slices.Contains(cfg.ExcludedCategories, category) {
			_, _ = fmt.Fprintf(stderr, "Warning: %s is both in --fail-on and excluded, so it can never fail the scan\n", category)
		}
	}
	debugf := newDebug(cfg)
	debugf("Starting scan for directory: %s", cfg.Dir)
	result, err := h.analyse(cfg, debugf, nil)
	if err != nil {
		return err
	}
	if cfg.CompareDir != "" {
		return h.compare(cfg, result, debugf)
	}
	suggestions := result.suggestions

	coverage := score.Of(result.skipped, len(suggestions))
	debugf("Coverage score: %s", coverage)

	report := output.Report{
		Suggestions:   suggestions,
		Format:        cfg.Output,
		DestPath:      cfg.OutputFile,
		Writer:        cfg.Out,
		Anchor:        sarifAnchor(cfg.Dir, result.artifacts),
		Score:         coverage,
		Weakened:      result.weaknesses,
		NotApplicable: result.notApplicable,
		Platforms:     result.platforms,
		Gate:          reportGate(result.gate),
		Covered:       result.covered,
	}
	if err = h.OutputService.Response(report); err != nil {
		debugf("Output error: %v", err)
		return err
	}
	h.addStepSummary(cfg, report)

	if cfg.Badge != "" {
		if err := score.Write(cfg.Badge, coverage); err != nil {
			return err
		}
		debugf("Wrote badge %s", cfg.Badge)
	}

	uncovered := make([]string, 0, len(suggestions))
	for _, s := range suggestions {
		uncovered = append(uncovered, s.ID)
	}

	if cfg.WriteBaseline {
		acceptedWeaknesses := make(map[string]string, len(result.weaknesses))
		for _, weakness := range result.weaknesses {
			acceptedWeaknesses[weakness.Category] = weakness.Verdict
		}
		if err := baseline.Write(cfg.Baseline, uncovered, acceptedWeaknesses); err != nil {
			return err
		}
		debugf("Wrote %d categories to baseline %s", len(uncovered), cfg.Baseline)
		return nil
	}

	failing, err := h.enforceableCategories(cfg, uncovered, result.weaknesses, debugf)
	if err != nil {
		return err
	}

	if !failing.empty() {
		debugf("Failing scan: %s", failing.Error())
		return models.NewEnforceError(failing.Error())
	}

	debugf("Scan completed successfully")
	return nil
}

// compare reports what the scanned change made worse than its base, and
// fails on that alone.
func (h *Handler) compare(cfg *config.Config, head *scanResult, debugf debugFunc) error {
	baseCfg := *cfg
	baseCfg.Dir, baseCfg.Out = cfg.CompareDir, nil
	if cfg.RequiredChecks && cfg.Repo == nil {
		if repo, err := gate.Origin(cfg.Dir); err == nil {
			baseCfg.Repo = &repo
		}
	}
	debugf("Comparing with %s", cfg.CompareDir)
	base, err := h.analyse(&baseCfg, debugf, nil)
	if err != nil {
		return fmt.Errorf("scanning the base: %w", err)
	}
	found := regressions(base, head)
	report := output.Report{
		Format:   cfg.Output,
		DestPath: cfg.OutputFile,
		Writer:   cfg.Out,
		Compare:  &output.Comparison{Base: cmp.Or(cfg.Compare, cfg.CompareDir), Regressions: found},
	}
	if err = h.OutputService.Response(report); err != nil {
		return err
	}
	h.addStepSummary(cfg, report)
	if len(found) == 0 {
		return nil
	}
	categories := make([]string, 0, len(found))
	for _, r := range found {
		if !slices.Contains(categories, r.Category) {
			categories = append(categories, r.Category)
		}
	}
	return models.NewEnforceError(fmt.Sprintf("CI got worse than %s in %s", cmp.Or(cfg.Compare, cfg.CompareDir), strings.Join(categories, ", ")))
}

// regressions lists the categories head protects less than base: one that
// lost every tool, or whose verdict fell. In a category whose verdict held, it
// lists the tools that stopped enforcing. Unknown is no evidence either way,
// and a category head excludes or has nothing for is not lost.
func regressions(base, head *scanResult) []output.Regression {
	headCoverage := make(map[string]output.Coverage, len(head.covered))
	for _, c := range head.covered {
		headCoverage[c.Category] = c
	}
	baseRuns, headRuns := base.runs(), head.runs()
	var found []output.Regression
	for _, was := range base.covered {
		if slices.Contains(head.skipped, was.Category) {
			continue
		}
		now, covered := headCoverage[was.Category]
		if !covered {
			found = append(found, output.Regression{Category: was.Category, Was: was.Verdict, Now: output.NotCovered, Removed: toolNames(was.Tools)})
			continue
		}
		before, after := grading.Verdict(was.Verdict), grading.Verdict(now.Verdict)
		if before == grading.Unknown || after == grading.Unknown || !grading.Worse(after, before) {
			found = append(found, toolRegressions(was, now, baseRuns, headRuns)...)
			continue
		}
		regression := output.Regression{Category: was.Category, Was: was.Verdict, Now: now.Verdict}
		if i := slices.IndexFunc(head.weaknesses, func(w output.Weakness) bool { return w.Category == was.Category }); i >= 0 {
			w := head.weaknesses[i]
			regression.Location, regression.Reason, regression.Repair = w.Location, w.Reason, w.Repair
		}
		found = append(found, regression)
	}
	return found
}

// toolRegressions lists the tools that were enforcing and are now weaker or
// gone, which the category's verdict hides when another tool or a cap decides
// it. A tool that is gone counts as replaced when another became enforcing. Of
// a tool that still enforces in one step, it lists the steps that stopped.
func toolRegressions(was, now output.Coverage, baseRuns, headRuns []grading.Run) []output.Regression {
	enforcing := string(grading.Enforcing)
	find := func(tools []output.Tool, name string) *output.Tool {
		i := slices.IndexFunc(tools, func(t output.Tool) bool { return strings.EqualFold(t.Name, name) })
		if i < 0 {
			return nil
		}
		return &tools[i]
	}
	replaced := slices.ContainsFunc(now.Tools, func(t output.Tool) bool {
		before := find(was.Tools, t.Name)
		return t.Verdict == enforcing && (before == nil || before.Verdict != enforcing)
	})
	var found []output.Regression
	for _, before := range was.Tools {
		if before.Verdict != enforcing {
			continue
		}
		regression := output.Regression{Category: was.Category, Tool: before.Name, Was: enforcing}
		after := find(now.Tools, before.Name)
		switch {
		case after == nil && replaced:
			continue
		case after == nil:
			regression.Now = output.ToolRemoved
		case grading.Weakened(grading.Verdict(after.Verdict)):
			regression.Now, regression.Location = after.Verdict, strings.Join(after.Locations, " and ")
		default:
			weakened := grading.WeakenedRuns(runsOf(baseRuns, was.Category, before.Name), runsOf(headRuns, was.Category, before.Name))
			if len(weakened) == 0 {
				continue
			}
			describeSteps(&regression, weakened)
		}
		found = append(found, regression)
	}
	return found
}

func toolNames(tools []output.Tool) []string {
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	return names
}

// enforcement is what should fail the scan. The two are kept apart because a
// missing category and a control that cannot fail a build are different
// problems and read as nonsense under one heading.
type enforcement struct {
	uncovered []string
	weakened  []string
}

func (e enforcement) empty() bool {
	return len(e.uncovered) == 0 && len(e.weakened) == 0
}

func (e enforcement) Error() string {
	var parts []string
	if len(e.uncovered) > 0 {
		parts = append(parts, "uncovered categories: "+strings.Join(e.uncovered, ", "))
	}
	if len(e.weakened) > 0 {
		parts = append(parts, "controls that cannot fail a build: "+strings.Join(e.weakened, ", "))
	}
	return strings.Join(parts, "; ")
}

// enforceableCategories narrows uncovered categories to those that should fail
// the scan: not accepted in the baseline, and named by --fail-on if given.
func (h *Handler) enforceableCategories(cfg *config.Config, uncovered []string, weaknesses []output.Weakness, debugf debugFunc) (enforcement, error) {
	var result enforcement
	if !cfg.Enforce && len(cfg.FailOn) == 0 && !cfg.FailOnWeakened {
		return result, nil
	}

	var accepted *baseline.Baseline
	if cfg.Baseline != "" {
		loaded, err := baseline.Load(cfg.Baseline)
		if err != nil {
			return result, err
		}
		accepted = loaded
		debugf("Loaded baseline %s with %d accepted categories", cfg.Baseline, len(loaded.Categories))
	}

	// FailOn is canonicalised by config, so an exact match is enough here.
	selected := make(map[string]bool, len(cfg.FailOn))
	for _, c := range cfg.FailOn {
		selected[c] = true
	}

	// An uncovered category only fails when enforcement was asked for;
	// --fail-on-weakened on its own is about weakened controls.
	if cfg.Enforce || len(cfg.FailOn) > 0 {
		for _, category := range uncovered {
			if accepted.Contains(category) {
				debugf("Category %s is accepted by the baseline", category)
				continue
			}
			if len(selected) > 0 && !selected[category] {
				continue
			}
			result.uncovered = append(result.uncovered, category)
		}
	}

	if !cfg.FailOnWeakened {
		return result, nil
	}

	for _, weakness := range weaknesses {
		if len(selected) > 0 && !selected[weakness.Category] {
			continue
		}
		if recorded, ok := accepted.AcceptedVerdict(weakness.Category); ok {
			if !grading.Worse(grading.Verdict(weakness.Verdict), grading.Verdict(recorded)) {
				debugf("Category %s is accepted by the baseline at %s", weakness.Category, recorded)
				continue
			}
			debugf("Category %s was accepted at %s but is now %s", weakness.Category, recorded, weakness.Verdict)
		}
		result.weakened = append(result.weakened, fmt.Sprintf("%s (%s)", weakness.Category, weakness.Verdict))
	}

	return result, nil
}

// Setup builds a Handler with the default services and any custom rules.
func Setup(custom ...rules.FileRule) (*Handler, error) {
	rulesService, err := rules.NewRulesService(custom...)
	if err != nil {
		return nil, err
	}
	repoScanner := scanner.NewRepositoryScanner()
	scanService := scanner.NewScanService(repoScanner)
	suggestionService, err := suggester.NewSuggestionService()
	if err != nil {
		return nil, err
	}
	matchService := matcher.NewMatchService()
	outputService := output.NewOutputService()

	return NewHandler(rulesService, scanService, suggestionService, matchService, outputService), nil
}

// NewHandler builds a Handler from its services.
func NewHandler(rulesService rules.RuleService, scanService scanner.Scanner,
	suggestionService suggester.Suggester, matchService matcher.Matcher,
	outputService output.Output) *Handler {

	return &Handler{
		RulesService:      rulesService,
		ScanService:       scanService,
		SuggestionService: suggestionService,
		MatchService:      matchService,
		OutputService:     outputService,
	}
}

func reportGate(merge *gate.Gate) *output.Gate {
	if merge == nil {
		return nil
	}
	required := make([]string, 0, len(merge.Checks))
	for _, check := range merge.Checks {
		if context := utils.Printable(check.Context); !slices.Contains(required, context) {
			required = append(required, context)
		}
	}
	return &output.Gate{Branch: utils.Printable(merge.Branch), Required: required, Scanning: printable(merge.Scanning), Problems: printable(merge.Problems)}
}

func printable(values []string) []string {
	var escaped []string
	for _, value := range values {
		escaped = append(escaped, utils.Printable(value))
	}
	return escaped
}
