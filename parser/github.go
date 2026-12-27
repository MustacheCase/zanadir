package parser

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/MustacheCase/zanadir/internal/repofs"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/utils"
	"gopkg.in/yaml.v3"
)

// GithubParser reads GitHub Actions workflows.
type GithubParser struct{}

type workflowDef struct {
	Name string
	// yaml.v3 keeps "on" a string key rather than folding it to a boolean the
	// way YAML 1.1 would, so the field needs no alias.
	On       yaml.Node                 `yaml:"on"`
	Env      envMap                    `yaml:"env"`
	Defaults defaultsDef               `yaml:"defaults"`
	Jobs     map[string]workflowJobDef `yaml:"jobs"`
}

// defaultsDef is a defaults: block. Its working-directory is where run: steps
// start unless they name their own. One that cannot be read is left out.
type defaultsDef struct {
	workingDirectory string
}

func (d *defaultsDef) UnmarshalYAML(node *yaml.Node) error {
	var defaults struct {
		Run struct {
			WorkingDirectory string `yaml:"working-directory"`
		} `yaml:"run"`
	}
	if node.Decode(&defaults) == nil {
		d.workingDirectory = defaults.Run.WorkingDirectory
	}
	return nil
}

var wholeEnvRef = regexp.MustCompile(`\$\{\{\s*env\.([A-Za-z_][\w-]*)\s*\}\}`)

// workingDirectory is where a run: step starts, its own or the defaults'.
// ${{ env.NAME }} is put in from env; any other expression cannot be read,
// so the step is taken to start in the root.
func workingDirectory(dir string, env map[string]string) string {
	dir = wholeEnvRef.ReplaceAllStringFunc(dir, func(ref string) string {
		if value, ok := env[wholeEnvRef.FindStringSubmatch(ref)[1]]; ok {
			return value
		}
		return ref
	})
	if strings.Contains(dir, "${{") {
		return ""
	}
	return dir
}

type workflowJobDef struct {
	Name            string          `yaml:"name"`
	Uses            usesRef         `yaml:"uses"`
	If              string          `yaml:"if"`
	ContinueOnError continueOnError `yaml:"continue-on-error"`
	Needs           stringList      `yaml:"needs"`
	With            map[string]any  `yaml:"with"`
	Env             envMap          `yaml:"env"`
	Defaults        defaultsDef     `yaml:"defaults"`
	Steps           []stepDef       `yaml:"steps"`
}

type stepDef struct {
	ID               string          `yaml:"id"`
	Name             string          `yaml:"name"`
	Uses             usesRef         `yaml:"uses"`
	Run              string          `yaml:"run"`
	Shell            string          `yaml:"shell"`
	WorkingDirectory string          `yaml:"working-directory"`
	If               string          `yaml:"if"`
	ContinueOnError  continueOnError `yaml:"continue-on-error"`
	With             map[string]any  `yaml:"with"`
	Env              envMap          `yaml:"env"`
	Parallel         []stepDef       `yaml:"parallel"`
}

// stepRun returns step.Run as a shell command string. When shell: invokes Julia
// or Rscript directly (`shell: julia --color=yes {0}`, `shell: Rscript {0}`),
// the body is wrapped in `<tool> -e '...'` so multi-line code stays one command
// rather than splitting as shell.
func stepRun(step stepDef) string {
	if step.Run == "" {
		return ""
	}
	fields := strings.Fields(step.Shell)
	if len(fields) > 0 {
		switch filepath.Base(fields[0]) {
		case "julia", "julia.exe":
			return "julia -e '" + strings.ReplaceAll(step.Run, "'", `'\''`) + "'"
		case "Rscript", "Rscript.exe":
			return "Rscript -e '" + strings.ReplaceAll(step.Run, "'", `'\''`) + "'"
		}
	}
	return step.Run
}

// flatSteps lists the steps of parallel: groups in place of the group. Each
// still fails the job, at the wait the group ends with.
func flatSteps(steps []stepDef) []stepDef {
	var flat []stepDef
	for _, step := range steps {
		if step.Parallel != nil {
			flat = append(flat, flatSteps(step.Parallel)...)
			continue
		}
		flat = append(flat, step)
	}
	return flat
}

// reraised lists the steps that continue on error but whose failure a later step re-raises.
func reraised(steps []stepDef) map[string]bool {
	raised := map[string]bool{}
	for _, step := range steps {
		if step.ContinueOnError != (continueOnError{}) || !alwaysFails(step) {
			continue
		}
		for _, id := range failedOutcomes(step.If) {
			raised[id] = true
		}
	}
	return raised
}

var (
	failedOutcome = regexp.MustCompile(`^(?:steps\.([\w-]+)\.outcome\s*(?:==\s*'failure'|!=\s*'success')|'failure'\s*==\s*steps\.([\w-]+)\.outcome)$`)
	// success() is still true after a step that continued on error.
	statusChecks = strings.NewReplacer("always()", "true", "!cancelled()", "true", "success()", "true")
	failingExit  = regexp.MustCompile(`^(?:[^|#]*(?:;|&&)\s*)?exit\s+0*[1-9]\d*\s*(?:#.*)?$`)
)

// failedOutcomes lists the steps whose failure alone makes the condition hold.
func failedOutcomes(condition string) []string {
	condition = strings.TrimSpace(condition)
	if inner, ok := strings.CutPrefix(condition, "${{"); ok {
		condition, _ = strings.CutSuffix(strings.TrimSpace(inner), "}}")
	}
	condition = statusChecks.Replace(condition)
	if strings.ContainsAny(strings.ReplaceAll(condition, "!=", ""), "()!") {
		return nil
	}
	var ids []string
	for _, alternative := range strings.Split(condition, "||") {
		var id string
		for _, term := range strings.Split(alternative, "&&") {
			term = strings.TrimSpace(term)
			if term == "true" {
				continue
			}
			m := failedOutcome.FindStringSubmatch(term)
			if m == nil || id != "" {
				id = ""
				break
			}
			id = m[1] + m[2]
		}
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// retriedStep is the id of the step whose failure is all the condition asks
// for. Its outcome says so, not its conclusion: that is success after
// continue-on-error, and without it a failure stops the steps that follow.
func retriedStep(condition string) string {
	if ids := failedOutcomes(condition); len(ids) == 1 && !strings.Contains(condition, "||") {
		return ids[0]
	}
	return ""
}

// alwaysFails reports whether a step fails whatever happened before it.
func alwaysFails(step stepDef) bool {
	if pkg, _ := parseStepUsageStatement(string(step.Uses)); pkg == "actions/github-script" {
		script, _ := step.With["script"].(string)
		return strings.HasPrefix(strings.TrimSpace(script), "core.setFailed(")
	}
	var last string
	exits := 0
	for _, line := range strings.Split(step.Run, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		last = line
		if strings.Contains(line, "exit") {
			exits++
		}
	}
	return exits == 1 && failingExit.MatchString(last)
}

// envMap is an env: mapping. One set by an expression cannot be read.
type envMap map[string]string

func (e *envMap) UnmarshalYAML(node *yaml.Node) error {
	var values map[string]any
	if node.Kind != yaml.MappingNode || node.Decode(&values) != nil {
		return nil
	}
	*e = stepInputs(values)
	return nil
}

func withEnv(outer, inner map[string]string) map[string]string {
	if len(inner) == 0 {
		return outer
	}
	env := maps.Clone(outer)
	if env == nil {
		env = map[string]string{}
	}
	maps.Copy(env, inner)
	return env
}

// usesRef is a uses: value. "$/" names the workflow's own repository at the
// same commit, as "./" does.
type usesRef string

func (u *usesRef) UnmarshalYAML(node *yaml.Node) error {
	var value string
	if err := node.Decode(&value); err != nil {
		return err
	}
	if rest, ok := strings.CutPrefix(value, "$/"); ok {
		value = "./" + rest
	}
	*u = usesRef(value)
	return nil
}

// continueOnError is true, false, or an expression such as
// ${{ matrix.experimental }} that decides at run time. Decoding it as a bool
// aborted the scan of every repository that used an expression.
type continueOnError struct {
	always     bool
	expression string
}

func (c *continueOnError) UnmarshalYAML(node *yaml.Node) error {
	switch {
	case scalarIs(node, "true"):
		c.always = true
	case scalarIs(node, "false"):
	default:
		c.expression = node.Value
	}
	return nil
}

// condition is the expression as a condition grading cannot read, so the
// control grades unknown rather than either way.
func (c continueOnError) condition() string {
	if c.expression == "" {
		return ""
	}
	return "continue-on-error: " + c.expression
}

// triggerFilter is the map form of one event, e.g. "push: {branches: [main]}".
type triggerFilter struct {
	Branches       stringList `yaml:"branches"`
	BranchesIgnore stringList `yaml:"branches-ignore"`
	Types          stringList `yaml:"types"`
}

// parseTriggers reads the three shapes "on" can take: a single event, a list
// of events, or a map of events to their filters.
func parseTriggers(node *yaml.Node) []models.Trigger {
	switch node.Kind {
	case yaml.ScalarNode, yaml.SequenceNode:
		events := decodeStrings(node)
		triggers := make([]models.Trigger, 0, len(events))
		for _, event := range events {
			triggers = append(triggers, models.Trigger{Event: event})
		}
		if len(triggers) == 0 {
			return nil
		}
		return triggers

	case yaml.MappingNode:
		// Content alternates key, value. Decoding into a map would lose the
		// order events were written in.
		triggers := make([]models.Trigger, 0, len(node.Content)/2)
		for i := 0; i+1 < len(node.Content); i += 2 {
			event := node.Content[i].Value
			if event == "" {
				continue
			}
			// A null value is "push:" with no filters; anything that is not a
			// mapping, such as schedule's list of crons, carries no branches.
			var filter triggerFilter
			if node.Content[i+1].Kind == yaml.MappingNode {
				_ = node.Content[i+1].Decode(&filter)
			}
			triggers = append(triggers, models.Trigger{Event: event, Branches: filter.Branches,
				IgnoredBranches: filter.BranchesIgnore, Types: filter.Types})
		}
		if len(triggers) == 0 {
			return nil
		}
		return triggers
	}
	return nil
}

// stepInputs flattens "with" to strings. Values are written as booleans and
// numbers as often as strings, and every consumer wants to match text.
func stepInputs(with map[string]any) map[string]string {
	if len(with) == 0 {
		return nil
	}
	inputs := make(map[string]string, len(with))
	for key, value := range with {
		inputs[key] = fmt.Sprint(value)
	}
	return inputs
}

// GithubWorkflows lists the workflows: only files directly in the directory,
// since GitHub ignores the rest.
func GithubWorkflows(root string) []string {
	return utils.YAMLFiles(filepath.Join(root, ".github", "workflows"))
}

// Exists reports whether root has a GitHub Actions workflow.
func (g *GithubParser) Exists(root string) bool {
	return len(GithubWorkflows(root)) > 0
}

// Parse reads root's GitHub Actions workflows, grading reusable workflows by their callers.
func (g *GithubParser) Parse(root string) ([]*models.Artifact, error) {
	var artifacts []*models.Artifact
	defaults := map[*models.Artifact]map[string]string{}
	disabled := disabledWorkflows(root)
	for _, path := range GithubWorkflows(root) {
		artifact, inputs, err := g.parseGithubWorkflow(root, path)
		if err != nil {
			return nil, err
		}
		if rel, err := filepath.Rel(root, path); err == nil && disabled[filepath.ToSlash(rel)] {
			// Turned off, it still runs when another workflow calls it.
			artifact.Disabled = true
			artifact.Triggers = slices.DeleteFunc(artifact.Triggers, func(t models.Trigger) bool { return t.Event != "workflow_call" })
		}
		artifacts = append(artifacts, artifact)
		defaults[artifact] = inputs
	}
	inheritCallers(artifacts, defaults)
	for _, a := range artifacts {
		a.Disabled = a.Disabled && !slices.ContainsFunc(a.Triggers, func(t models.Trigger) bool { return t.Event != "workflow_call" })
	}
	return artifacts, nil
}

// disabledWorkflows reads models.DisabledWorkflowsFile, which only a fetch
// writes.
func disabledWorkflows(root string) map[string]bool {
	data, err := repofs.ReadFile(root, filepath.Join(root, filepath.FromSlash(models.DisabledWorkflowsFile)))
	if err != nil {
		return nil
	}
	paths := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			paths[line] = true
		}
	}
	return paths
}

const localWorkflows = "./.github/workflows/"

// inheritCallers grades a local reusable workflow by what calls it: on:
// workflow_call says nothing about when it runs, its callers' triggers do.
// A chain of calls settles within as many passes as there are workflows.
// The callers' conditions carry over too, and with a single caller the
// called jobs report their checks as "caller / job", as GitHub names them.
// The callers' with: values, over the inputs' defaults, are put in place.
func inheritCallers(artifacts []*models.Artifact, defaults map[*models.Artifact]map[string]string) {
	byFile := map[string]*models.Artifact{}
	for _, a := range artifacts {
		byFile[localWorkflows+filepath.Base(a.Location)] = a
	}
	callers := map[*models.Artifact][]*models.Job{}
	for range artifacts {
		changed := false
		for _, caller := range artifacts {
			for _, job := range caller.Jobs {
				called := byFile[job.Package]
				if called == nil || called == caller || !called.HasTrigger("workflow_call") {
					continue
				}
				if !slices.Contains(callers[called], job) {
					callers[called] = append(callers[called], job)
				}
				for _, trigger := range caller.Triggers {
					if !called.HasTrigger(trigger.Event) {
						called.Triggers = append(called.Triggers, trigger)
						changed = true
					}
				}
			}
		}
		if !changed {
			break
		}
	}
	for _, called := range callersFirst(artifacts, callers) {
		jobs := callers[called]
		allMayFail := !slices.ContainsFunc(jobs, func(j *models.Job) bool { return !j.ContinueOnError })
		var variants []map[string]string
		for _, caller := range jobs {
			values := maps.Clone(defaults[called])
			if values == nil {
				values = map[string]string{}
			}
			maps.Copy(values, caller.With)
			variants = append(variants, values)
		}
		for _, job := range called.Jobs {
			job.Run = withInputs(job.Run, variants)
			for key, value := range job.With {
				job.With[key] = withInputs(value, variants)
			}
			job.ContinueOnError = job.ContinueOnError || allMayFail
			for _, caller := range jobs {
				job.JobIf = joinConditions(job.JobIf, caller.JobIf)
			}
			if len(jobs) == 1 {
				job.Check = jobs[0].Check + " / " + job.Check
			}
		}
	}
}

// callersFirst orders the called workflows so a caller that is itself called
// has its own callers' conditions and inputs before it passes them on.
func callersFirst(artifacts []*models.Artifact, callers map[*models.Artifact][]*models.Job) []*models.Artifact {
	owner := map[*models.Job]*models.Artifact{}
	for _, a := range artifacts {
		for _, job := range a.Jobs {
			owner[job] = a
		}
	}
	depth := map[*models.Artifact]int{}
	for range artifacts {
		for called, jobs := range callers {
			for _, job := range jobs {
				if d := depth[owner[job]] + 1; d > depth[called] && d <= len(artifacts) {
					depth[called] = d
				}
			}
		}
	}
	order := slices.Collect(maps.Keys(callers))
	slices.SortFunc(order, func(a, b *models.Artifact) int {
		return cmp.Or(depth[a]-depth[b], strings.Compare(a.Location, b.Location))
	})
	return order
}

// withInputs puts each caller's inputs into text; callers passing different
// values give one line each.
func withInputs(text string, variants []map[string]string) string {
	if !strings.Contains(text, "inputs.") {
		return text
	}
	var lines []string
	for _, values := range variants {
		whole := wholeInputRef.ReplaceAllStringFunc(text, func(ref string) string {
			if value, ok := values[wholeInputRef.FindStringSubmatch(ref)[1]]; ok {
				return value
			}
			return ref
		})
		if line := substitute(whole, inputRef, values); !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func callInputDefaults(on *yaml.Node) map[string]string {
	var declared struct {
		WorkflowCall struct {
			Inputs map[string]struct {
				Default yaml.Node `yaml:"default"`
			} `yaml:"inputs"`
		} `yaml:"workflow_call"`
	}
	if on.Kind != yaml.MappingNode || on.Decode(&declared) != nil {
		return nil
	}
	values := map[string]string{}
	for name, input := range declared.WorkflowCall.Inputs {
		if input.Default.Kind == yaml.ScalarNode {
			values[name] = input.Default.Value
		}
	}
	return values
}

func (g *GithubParser) parseGithubWorkflow(root, filePath string) (*models.Artifact, map[string]string, error) {
	var wf workflowDef
	if err := readYAML(root, filePath, &wf); err != nil {
		return unreadable(filePath, err), nil, nil
	}

	actions := &composites{root: root}
	var jobs []*models.Job
	for jobName, job := range wf.Jobs {
		// A job calling a reusable workflow has no steps but still reports a
		// check, as "name / called job".
		if job.Uses != "" {
			pkg, version := parseStepUsageStatement(string(job.Uses))
			jobs = append(jobs, &models.Job{Name: jobName, Check: cmp.Or(job.Name, jobName), Needs: job.Needs,
				Package: pkg, Version: version, With: stepInputs(job.With),
				ContinueOnError: job.ContinueOnError.always, JobIf: joinConditions(job.If, job.ContinueOnError.condition())})
		}
		jobEnv := withEnv(wf.Env, job.Env)
		steps := flatSteps(job.Steps)
		raised := reraised(steps)
		retryable := map[string]*models.Job{}
		for _, step := range steps {
			record := &models.Job{
				Name: jobName,
				// Either level means a failure here cannot fail the build.
				ContinueOnError: step.ContinueOnError.always && !raised[step.ID] || job.ContinueOnError.always,
				If:              joinConditions(step.If, step.ContinueOnError.condition()),
				JobIf:           joinConditions(job.If, job.ContinueOnError.condition()),
				Needs:           job.Needs,
				With:            stepInputs(step.With),
				Env:             withEnv(jobEnv, step.Env),
				Check:           cmp.Or(job.Name, jobName),
			}
			if step.ContinueOnError.condition() == "" {
				record.Retries = retryable[retriedStep(step.If)]
			}
			if step.ID != "" && step.ContinueOnError.always {
				retryable[step.ID] = record
			}

			// Tools invoked directly, e.g. "trivy fs .", only appear in Run.
			if step.Run != "" {
				record.Run = stepRun(step)
				record.WorkingDirectory = workingDirectory(cmp.Or(step.WorkingDirectory,
					job.Defaults.workingDirectory, wf.Defaults.workingDirectory), jobEnv)
				jobs = append(jobs, record)
				continue
			}
			if step.Uses == "" {
				continue
			}
			if strings.HasPrefix(string(step.Uses), "./") {
				jobs = append(jobs, actions.steps(string(step.Uses), record, 0)...)
			}
			pkgName, version := parseStepUsageStatement(string(step.Uses))
			if pkgName != "" {
				record.Package, record.Version = pkgName, version
				// Wrapper actions such as a retry or a problem matcher take the
				// command they run as an input.
				record.Run = cmp.Or(record.With["run"], record.With["command"])
				switch strings.ToLower(pkgName) {
				case cargoDenyAction:
					record.Run = cargoDenyCommand(record.With)
				case "goreleaser/goreleaser-action":
					record.Run = strings.TrimSpace("goreleaser " + record.With["args"])
				case "pre-commit/action":
					record.Run = "pre-commit run " + cmp.Or(record.With["extra_args"], "--all-files")
				case "j178/prek-action":
					if record.With["install-only"] != "true" {
						record.Run = "prek run " + cmp.Or(record.With["extra-args"], record.With["extra_args"], "--all-files")
					}
				case "aquasecurity/trivy-action":
					with := record.With
					var config string
					if with["trivy-config"] != "" {
						config = "--config " + with["trivy-config"]
					}
					record.Run = trivyCommand(scanType(with["scan-type"], "image"), with["scanners"], with["exit-code"], with["format"], config)
				case "github/codeql-action/init":
					record.Run = codeqlCommand(record.With["languages"])
				case "pypa/gh-action-pypi-publish":
					record.Run = pypiUpload(record.With)
				case "psf/black":
					record.Run = blackCommand(record.With)
				case "r-lib/actions/check-r-package":
					// args replaces the action's default when it is set, even to nothing.
					args, set := record.With["args"]
					if !set {
						args = `c("--no-manual", "--as-cran")`
					}
					record.Run = "R CMD check " + args
				}
				jobs = append(jobs, record)
			}
		}
	}

	return &models.Artifact{
		Name:     wf.Name,
		Triggers: parseTriggers(&wf.On),
		Jobs:     jobs,
		Location: filePath,
	}, callInputDefaults(&wf.On), nil
}

// Local composite actions nest; this bounds a chain that uses itself.
const compositeDepth = 8

// maxNestedFiles bounds the included files, templates or local actions one
// configuration reads: each can name many, so depth alone allows work that
// grows exponentially.
var maxNestedFiles = 500

type composites struct {
	root  string
	reads int
}

var inputRef = regexp.MustCompile(`\binputs\.([A-Za-z_][\w-]*)`)

// wholeInputRef is an expression that is only an input, replaced by its
// value verbatim even when that is a script.
var wholeInputRef = regexp.MustCompile(`\$\{\{\s*inputs\.([A-Za-z_][\w-]*)\s*\}\}`)

// steps reads a local composite action and returns its steps, run as
// part of the calling step: its job, triggers, condition and
// continue-on-error carry over. Its inputs come from the caller's with:, or
// their defaults. A Docker or JavaScript action has no steps to read.
func (c *composites) steps(uses string, caller *models.Job, depth int) []*models.Job {
	if depth >= compositeDepth || c.reads >= maxNestedFiles {
		return nil
	}
	c.reads++
	root := c.root
	dir := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(uses, "./")))
	data, err := repofs.ReadFile(root, filepath.Join(dir, "action.yml"))
	if err != nil {
		if data, err = repofs.ReadFile(root, filepath.Join(dir, "action.yaml")); err != nil {
			return nil
		}
	}
	var declared struct {
		Inputs map[string]struct {
			Default yaml.Node `yaml:"default"`
		} `yaml:"inputs"`
	}
	_ = decodeYAML(data, &declared)
	values := map[string]string{}
	for name, input := range declared.Inputs {
		if input.Default.Kind == yaml.ScalarNode {
			values[name] = input.Default.Value
		}
	}
	maps.Copy(values, caller.With)
	var action struct {
		Runs struct {
			Using string    `yaml:"using"`
			Steps []stepDef `yaml:"steps"`
		} `yaml:"runs"`
	}
	if decodeYAML([]byte(substitute(string(data), inputRef, values)), &action) != nil || action.Runs.Using != "composite" {
		return nil
	}

	var jobs []*models.Job
	steps := flatSteps(action.Runs.Steps)
	raised := reraised(steps)
	for _, step := range steps {
		record := *caller
		record.ContinueOnError = caller.ContinueOnError || step.ContinueOnError.always && !raised[step.ID]
		record.If = joinConditions(caller.If, joinConditions(step.If, step.ContinueOnError.condition()))
		record.Retries = nil // its If can hold the inner step's condition too
		record.With = stepInputs(step.With)
		record.Env = withEnv(caller.Env, step.Env)
		record.Package, record.Version, record.Run = "", "", stepRun(step)
		switch {
		case step.Run != "":
		case strings.HasPrefix(string(step.Uses), "./"):
			jobs = append(jobs, c.steps(string(step.Uses), &record, depth+1)...)
			fallthrough
		case step.Uses != "":
			record.Package, record.Version = parseStepUsageStatement(string(step.Uses))
			record.Run = cmp.Or(record.With["run"], record.With["command"])
			if strings.EqualFold(record.Package, cargoDenyAction) {
				record.Run = cargoDenyCommand(record.With)
			}
		default:
			continue
		}
		jobs = append(jobs, &record)
	}
	return jobs
}

func parseStepUsageStatement(use string) (string, string) {
	// from octo-org/another-repo/.github/workflows/workflow.yml@v1 get octo-org/another-repo/.github/workflows/workflow.yml and v1
	// from ./.github/workflows/workflow-2.yml interpret as only the name

	// from actions/cache@v3 get actions/cache and v3

	fields := strings.Split(use, "@")
	switch len(fields) {
	case 1:
		return use, ""
	case 2:
		return fields[0], fields[1]
	}
	return "", ""
}

// NewGithubParser returns a Parser for GitHub Actions.
func NewGithubParser() Parser {
	return &GithubParser{}
}

// scanType is the scan a trivy action or task is given, or its default. An
// expression, such as a matrix of scan types, cannot be read, so it is taken
// to be the default too.
func scanType(given, fallback string) string {
	if given == "" || strings.Contains(given, "$") {
		return fallback
	}
	return given
}

// codeqlCommand is the database CodeQL's init action creates. Its languages
// decide the category: actions alone checks workflows, not code. A list
// built from an expression cannot be read, and is left out.
func codeqlCommand(languages string) string {
	if strings.Contains(languages, "$") {
		languages = ""
	}
	fields := strings.FieldsFunc(languages, func(r rune) bool { return strings.ContainsRune("[]\"', \t\n", r) })
	if len(fields) == 0 {
		return "codeql database create"
	}
	return "codeql database create --language=" + strings.Join(fields, ",")
}

// blackCommand is the command the psf/black action runs. options replaces its
// --check --diff default, so options set without --check only reformats, and
// the deprecated black_args replaces both options and src.
func blackCommand(with map[string]string) string {
	if with["black_args"] != "" {
		return "black " + with["black_args"]
	}
	options, ok := with["options"]
	if !ok {
		options = "--check --diff"
	}
	src, ok := with["src"]
	if !ok {
		src = "."
	}
	command := "black"
	for _, part := range []string{options, src} {
		if part != "" {
			command += " " + part
		}
	}
	return command
}

const cargoDenyAction = "embarkstudios/cargo-deny-action"

// cargoDenyCommand is the command cargo-deny-action runs. The checks it is
// given, in command or command-arguments, decide the category.
func cargoDenyCommand(with map[string]string) string {
	arguments, ok := with["arguments"]
	if !ok {
		arguments = "--all-features"
	}
	command := strings.Join([]string{"cargo deny", arguments, cmp.Or(with["command"], "check"), with["command-arguments"]}, " ")
	return strings.Join(strings.Fields(command), " ")
}

// pypiUpload is the twine command gh-action-pypi-publish runs. It attests only
// through trusted publishing, which a password turns off, and only to pypi.org.
func pypiUpload(with map[string]string) string {
	command := "twine upload"
	url := cmp.Or(with["repository-url"], with["repository_url"])
	if url != "" {
		command += " --repository-url " + url
	}
	attest := with["attestations"] == "" || strings.EqualFold(with["attestations"], "true")
	if attest && cmp.Or(with["user"], "__token__") == "__token__" && with["password"] == "" &&
		(url == "" || strings.Contains(url, "pypi.org")) {
		command += " --attestations"
	}
	return command
}

// trivyCommand is the command a trivy action or task runs, so one set of
// rules reads them all: which scanners run decides the categories.
func trivyCommand(scanType, scanners, exitCode, format, options string) string {
	command := []string{"trivy", scanType}
	for _, flag := range [][2]string{{"--scanners", scanners}, {"--exit-code", exitCode}, {"--format", format}} {
		if flag[1] != "" {
			command = append(command, flag[0], flag[1])
		}
	}
	return strings.TrimSpace(strings.Join(append(command, options), " "))
}
