// Package grading judges whether a control can actually fail a build, rather
// than only whether it is present.
package grading

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/MustacheCase/zanadir/internal/shell"
	"github.com/MustacheCase/zanadir/matcher"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/rules"
	"github.com/MustacheCase/zanadir/utils"
	"github.com/MustacheCase/zanadir/wrapper"
)

// Verdict says whether a control can fail a build.
type Verdict string

// Verdicts, strongest first.
const (
	Enforcing Verdict = "enforcing"
	Partial   Verdict = "partial"
	Advisory  Verdict = "advisory"
	Unknown   Verdict = "unknown"
)

// Assessment is a category's verdict and where the evidence for it sits.
type Assessment struct {
	Verdict  Verdict
	Location string
	// Reason explains a verdict the workflow alone does not show.
	Reason string
	// Repair is the smallest change that makes a weakened control enforcing.
	Repair string
	// AddTool says the only control is a bot outside the pipeline, so the
	// repair is a tool that runs in it.
	AddTool bool
	Tools   []Tool
}

// Required reports something about a job's place in a merge.
type Required func(job *models.Job) bool

// Merge is what a merge waits for, nil when unread: a job's check (Required),
// or its tool's code scanning alerts whatever the job's result (Scanned).
type Merge struct {
	Required, Scanned Required
}

// NotRequired is the reason a control that runs on pull requests is partial.
const NotRequired = "its check is not required to merge"

// TurnedOff is the reason a control in a disabled workflow is advisory.
const TurnedOff = "its workflow is disabled in the repository's settings"

// Unaudited grades a dependency scanning control partial when the lockfile
// installs packages that no scanner can look up, and names them.
func Unaudited(a Assessment, lockfile string, packages []string) Assessment {
	if a.Verdict != Enforcing || len(packages) == 0 {
		return a
	}
	a.Verdict, a.Reason = Partial, unauditedReason(lockfile, packages)
	return a
}

// UncoveredEcosystems grades enforcing dependency scanning partial when the
// enforcing tools do not cover every language detected from repository manifests.
// An empty tool scope means unrestricted coverage.
func UncoveredEcosystems(a Assessment, languages []string) Assessment {
	if a.Verdict != Enforcing || len(languages) == 0 {
		return a
	}
	var names, supported []string
	located := true
	for _, tool := range a.Tools {
		if tool.Verdict != Enforcing {
			continue
		}
		if len(tool.Ecosystems) == 0 {
			return a
		}
		names = append(names, tool.Name)
		supported = append(supported, tool.Ecosystems...)
		located = located && slices.Contains(tool.Locations, a.Location)
	}
	if len(names) == 0 {
		return a
	}
	supported = sortedUnique(supported)
	var missing []string
	for _, language := range languages {
		if !slices.Contains(supported, language) {
			missing = append(missing, language)
		}
	}
	if len(missing) == 0 {
		return a
	}
	missing = slices.DeleteFunc(missing, func(language string) bool {
		for _, tool := range a.Tools {
			if tool.Verdict == Unknown && (len(tool.Ecosystems) == 0 || slices.Contains(tool.Ecosystems, language)) {
				return true
			}
		}
		return false
	})
	if len(missing) == 0 {
		a.Verdict, a.Reason = Unknown, ""
		return a
	}
	verb := "check"
	names = sortedUnique(names)
	if len(names) == 1 {
		verb = "checks"
	}
	a.Verdict = Partial
	// The reason names every enforcing tool; a file one of them does not run in would credit it wrongly.
	if !located {
		a.Location = ""
	}
	a.Reason = fmt.Sprintf("%s %s only %s; %s dependencies detected from repository manifests have no enforcing SCA check",
		strings.Join(names, ", "), verb, strings.Join(supported, ", "), strings.Join(sortedUnique(missing), ", "))
	coverers := map[string][]string{}
	missing = sortedUnique(missing)
	for _, tool := range a.Tools {
		if tool.Verdict != Advisory && tool.Verdict != Partial {
			continue
		}
		var covered []string
		for _, language := range missing {
			if len(tool.Ecosystems) == 0 || slices.Contains(tool.Ecosystems, language) {
				covered = append(covered, language)
			}
		}
		if len(covered) == 0 {
			continue
		}
		scope := "them"
		if len(covered) != len(missing) {
			scope = strings.Join(covered, ", ") + " dependencies"
		}
		coverers[scope] = append(coverers[scope], tool.Name)
	}
	var coverage []string
	for scope, tools := range coverers {
		tools = sortedUnique(tools)
		verb := "cover"
		if len(tools) == 1 {
			verb = "covers"
		}
		coverage = append(coverage, fmt.Sprintf("%s %s %s but cannot block a merge", strings.Join(tools, ", "), verb, scope))
	}
	if len(coverage) > 0 {
		a.Reason += " (" + strings.Join(sortedUnique(coverage), "; ") + ")"
	}
	return a
}

func sortedUnique(values []string) []string {
	values = slices.Clone(values)
	slices.Sort(values)
	return slices.Compact(values)
}

// unauditedNames is how many packages a reason names before it counts the rest.
const unauditedNames = 3

func unauditedReason(lockfile string, packages []string) string {
	names := strings.Join(packages[:min(len(packages), unauditedNames)], ", ")
	if rest := len(packages) - unauditedNames; rest > 0 {
		names = fmt.Sprintf("%s and %d more", names, rest)
	}
	return fmt.Sprintf("%s installs %s from a git or URL source, which no dependency scanner can look up", lockfile, names)
}

var gatingEvents = map[string]bool{
	"pull_request":        true,
	"pull_request_target": true,
	"merge_group":         true,
}

// Unknown outranks the reported verdicts, so one unreadable control keeps a
// category quiet.
var strength = map[Verdict]int{
	Advisory:  0,
	Partial:   1,
	Unknown:   2,
	Enforcing: 3,
}

// Grade judges one matched control.
func Grade(finding *matcher.Finding) Verdict {
	verdict, _ := grade(finding)
	return verdict
}

// grade judges one matched control and, when it is weakened, says how to repair it.
func grade(finding *matcher.Finding) (Verdict, string) {
	if finding == nil || finding.Artifact == nil {
		return Unknown, ""
	}
	if finding.Artifact.Disabled {
		return Advisory, "enable the workflow in the repository's Actions settings"
	}
	if finding.Artifact.OutsidePipeline {
		return Advisory, "add a scanner that runs on pull requests: " + cmp.Or(finding.Tool, finding.RuleID) + " proposes updates but cannot block a merge"
	}

	shipping := finding.Category == string(models.SupplyChain)
	tool := cmp.Or(finding.Tool, finding.RuleID)
	if job := finding.Job; job != nil {
		if job.ContinueOnError {
			return Advisory, continueRepair(finding.Artifact.Location, "the step")
		}
		// The shell's way of saying continue-on-error: "|| true", "if ! …".
		if runIsSwallowed(finding.Rule, job) {
			return Advisory, fmt.Sprintf("let %s's exit status fail the step: drop the `|| …` or the `if` that discards it", tool)
		}
		// A manual step may be the release itself; the file cannot say.
		if job.Manual && shipping {
			return Unknown, ""
		}
		if job.Manual {
			return Advisory, manualRepair(finding.Artifact.Location)
		}
		if verdict, repair, found := toolSpecific(finding.Rule, job, finding.Artifact.ToolConfigs, tool); found {
			if !Weakened(verdict) {
				repair = ""
			}
			return verdict, repair
		}
		// An if: can reference arbitrary context, so only one that skips nothing,
		// or only a bot, is read.
		if !unconditional(job.If) || !unconditional(job.JobIf) {
			return Unknown, ""
		}
	}

	// A match on the workflow's name cannot say which step runs the tool, but
	// a workflow whose every step may fail cannot fail at all.
	if finding.Job == nil && len(finding.Artifact.Jobs) > 0 &&
		!slices.ContainsFunc(finding.Artifact.Jobs, func(job *models.Job) bool { return !job.ContinueOnError }) {
		return Advisory, continueRepair(finding.Artifact.Location, "its jobs")
	}
	if shipping {
		verdict := gradeShipping(finding.Artifact)
		if verdict == Advisory {
			return verdict, "run it on releases or pushes to the default branch, not only on a schedule"
		}
		return verdict, ""
	}
	verdict := gradeTriggers(finding.Artifact)
	if Weakened(verdict) && (finding.Rule == nil || !finding.Rule.NoPullRequests) {
		return verdict, pullRequestRepair(finding.Artifact.Location)
	}
	return verdict, ""
}

// neverSkips matches one part of a condition that skips nothing, or only a bot:
// a status check that is true while nothing has failed, or a login that is not
// a bot's. A bot's login ends in [bot], which no person's can.
var neverSkips = regexp.MustCompile(`^(?:always\(\)|success\(\)|!\s*cancelled\(\)|` +
	`github\.(?:actor|triggering_actor|event\.pull_request\.user\.login)\s*!=\s*'[^']*\[bot\]')$`)

// expressionMarks takes off the ${{ }} an if: may be written in.
var expressionMarks = strings.NewReplacer("${{", "", "}}", "")

// unconditional reports whether an if: can be graded as if it were not there:
// it is empty, or neverSkips reads every part of it. Anything else, a || or a
// parenthesis included, may skip the control.
func unconditional(condition string) bool {
	if condition == "" {
		return true
	}
	condition = expressionMarks.Replace(condition)
	for _, part := range strings.Split(condition, "&&") {
		if !neverSkips.MatchString(strings.TrimSpace(part)) {
			return false
		}
	}
	return true
}

// platformOf names the CI system a configuration file belongs to, from its path.
func platformOf(location string) string {
	path := strings.ToLower(filepath.ToSlash(location))
	for _, platform := range []string{".github/", "gitlab", "azure", "bitbucket", "jenkinsfile", ".circleci/"} {
		if strings.Contains(path, platform) {
			return platform
		}
	}
	return ""
}

func continueRepair(location, where string) string {
	switch platformOf(location) {
	case ".github/":
		return "remove `continue-on-error: true` from " + where
	case "gitlab":
		return "remove `allow_failure: true` from the job"
	case "azure":
		return "remove `continueOnError: true` from " + where
	case "bitbucket":
		return "move the command from `after-script` into `script`: an after-script failure never fails the step"
	case "jenkinsfile":
		return "remove the `catchError` that sets the build result to SUCCESS"
	}
	return "stop " + where + " from passing when the tool fails"
}

func manualRepair(location string) string {
	switch platformOf(location) {
	case "gitlab":
		return "remove `when: manual` so it runs in every merge request pipeline"
	case "bitbucket":
		return "remove `trigger: manual` so it runs on every pull request"
	}
	return "run it automatically on every pull request, not only when somebody starts it"
}

func pullRequestRepair(location string) string {
	switch platformOf(location) {
	case ".github/":
		return "run it on pull requests: add `pull_request` to the workflow's `on:`, or move the step to a workflow that has it"
	case "azure":
		return "run it on pull requests: add a `pr:` trigger to the pipeline"
	case "bitbucket":
		return "run it under `pull-requests:` so it checks changes before they merge"
	}
	return "run it on pull requests so it checks changes before they merge"
}

func runIsSwallowed(rule *rules.Rule, job *models.Job) bool {
	if rule == nil || rule.Regex == nil {
		return false
	}
	run := matcher.RuleRun(job, rule)
	return shell.Swallowed(run, func(command string) bool { return len(matcher.Commands(command, rule)) > 0 })
}

// weakenedRuns grades a step weakened only when every run of the tool in it
// is: `if govulncheck ./...; then exit 0; fi; govulncheck -format json ./...`
// gates on the first run and only prints with the second. The step gets the
// strongest of the runs' weakened verdicts.
func weakenedRuns(checks []rules.WeakenedWhen, run string, commands []string) (Verdict, string, bool) {
	if run == "" {
		return "", "", false
	}
	var verdict Verdict
	var weakening string
	for _, command := range commands {
		i := slices.IndexFunc(checks, func(check rules.WeakenedWhen) bool {
			return check.RunMatches != nil && check.RunMatches.MatchString(command)
		})
		if i < 0 {
			return "", "", false
		}
		if v := Verdict(checks[i].Verdict); verdict == "" || stronger(v, verdict) {
			verdict, weakening = v, strings.TrimSpace(checks[i].RunMatches.FindString(command))
		}
	}
	return verdict, weakening, verdict != ""
}

// reportOutputFlag finds the file a weakened command writes its report to:
// the value after --output, -o or --output=.
var reportOutputFlag = regexp.MustCompile(`(?:^|\s)(?:--output[= ]|-o[= ])\s*("[^"]*"|'[^']*'|\S+)`)

// failsOnReport reports whether a weakened command writes its report to a
// file and the text after it fails on that file (#852). weakenedRuns has
// already found every command weakened.
func failsOnReport(run string, raw []string) bool {
	for _, command := range raw {
		start, m := strings.Index(run, command), reportOutputFlag.FindStringSubmatchIndex(command)
		if start < 0 || m == nil {
			continue
		}
		path := strings.Trim(command[m[2]:m[3]], `"'`)
		if !strings.ContainsAny(path, "./") {
			continue
		}
		after := run[start+m[1]:]
		if j := strings.Index(after, path); j >= 0 && shell.Reraises(after[j+len(path):]) {
			return true
		}
	}
	return false
}

// runtimeExpression is GitHub's ${{ }} or Azure's $( ) and $[ ].
var runtimeExpression = regexp.MustCompile(`\$\{\{|\$\(|\$\[`)

// toolSpecific applies a rule's weakenedWhen and exitsZeroUnless checks.
func toolSpecific(rule *rules.Rule, job *models.Job, configs map[string]bool, tool string) (Verdict, string, bool) {
	if rule == nil {
		return "", "", false
	}

	// A step matched by its name or action, with no command of the tool's
	// own, is read whole.
	run := matcher.RuleRun(job, rule)
	commands := []string{run}
	raw := commands
	var matched []string
	if rule.Regex != nil {
		if matched = matcher.Commands(run, rule); len(matched) > 0 {
			raw = append([]string(nil), matched...)
			env := envAssignments(rule, job.Env)
			for i, command := range matched {
				matched[i] = env + shell.NormalizeCommand(command)
			}
			commands = matched
		}
	}
	failWith := ""
	if e := rule.ExitsZero; e != nil && (e.Input == "" || strings.HasPrefix(e.FailWith, "-")) {
		failWith = e.FailWith
	}
	if verdict, weakening, weakened := weakenedRuns(rule.Weakened, run, commands); weakened {
		if failsOnReport(run, raw) {
			return Unknown, "", true
		}
		return verdict, flagRepair(job, tool, failWith, weakening), true
	}
	for _, check := range rule.Weakened {
		if check.RunMatches != nil {
			continue
		}
		value, ok := job.With[check.Input]
		switch {
		case ok && strings.EqualFold(value, check.Equals):
			return Verdict(check.Verdict), fmt.Sprintf("remove `%s: %s` from the step", check.Input, value), true
		// An input set by an expression may be the weakening value or not.
		case ok && runtimeExpression.MatchString(value):
			return Unknown, "", true
		}
	}
	check := rule.ExitsZero
	repair := ""
	if failWith != "" {
		repair = flagRepair(job, tool, failWith, "")
	}
	if check != nil && len(matched) == 0 && (check.Input != "" || check.Never) &&
		slices.Contains(rule.ApplyOn, rules.FieldJobPackage) && job.Package != "" &&
		rule.Regex != nil && rule.Regex.MatchString(job.Package) &&
		(rule.Unless == nil || !rule.Unless.MatchString(job.Package)) {
		if check.Never {
			return Advisory, "", true
		}
		value := job.With[check.Input]
		// Even a flag written inside an expression may not reach the action.
		if runtimeExpression.MatchString(value) {
			return Unknown, "", true
		}
		matched = []string{value}
		switch {
		case check.SeparateStep:
			repair = fmt.Sprintf("add a second `%s` step with `%s: %s` after this one", job.Package, check.Input, check.FailWith)
		case check.FailWith != "":
			repair = inputRepair(check.Input, value, check.FailWith)
		}
	}
	verdict, found := exitsZero(check, matched, configs)
	return verdict, repair, found
}

// actionFlags are the inputs through which an action passes a flag to the
// command it runs; "" is an input that takes extra arguments.
var actionFlags = map[string]map[string]string{
	"aquasecurity/trivy-action":    {"--exit-code": "exit-code"},
	"pre-commit/action":            {"": "extra_args"},
	"j178/prek-action":             {"": "extra-args"},
	"goreleaser/goreleaser-action": {"": "args"},
}

// flagRepair adds failWith to a command, or swaps it for the weakening flag.
// A step that runs an action sets the flag through the action's inputs.
func flagRepair(job *models.Job, tool, failWith, weakening string) string {
	if job.Package != "" && (failWith != "" || weakening != "") {
		inputs := actionFlags[job.Package]
		name, value, _ := strings.Cut(failWith, " ")
		switch {
		case failWith != "" && inputs[name] != "" && value != "":
			return fmt.Sprintf("set `%s: %s` on the step", inputs[name], value)
		case failWith != "" && inputs[""] != "":
			return fmt.Sprintf("add `%s` to the step's `%s`", failWith, inputs[""])
		case failWith != "":
			return fmt.Sprintf("make the step pass `%s` to %s", failWith, tool)
		}
		return fmt.Sprintf("stop the step passing `%s` to %s", weakening, tool)
	}
	switch {
	case weakening != "" && failWith != "":
		return fmt.Sprintf("replace `%s` with `%s` in the %s command", weakening, failWith, tool)
	case weakening != "":
		return fmt.Sprintf("remove `%s` from the %s command", weakening, tool)
	}
	return fmt.Sprintf("add `%s` to the %s command", failWith, tool)
}

const maxQuoted = 100

// inputRepair sets an action input that turns failing on, or adds the flag to
// an input that passes the tool its arguments.
func inputRepair(input, value, failWith string) string {
	if strings.HasPrefix(failWith, "-") && value != "" {
		failWith = utils.Truncate(value, maxQuoted) + " " + failWith
	}
	return fmt.Sprintf("set `%s: %s` on the step", input, failWith)
}

// envAssignments writes the env: variables a rule's checks name, and only those, as inline assignments.
func envAssignments(rule *rules.Rule, env map[string]string) string {
	var checks []string
	for _, check := range rule.Weakened {
		if check.RunMatches != nil {
			checks = append(checks, check.RunMatches.String())
		}
	}
	if e := rule.ExitsZero; e != nil {
		if e.RunMatches != nil {
			checks = append(checks, e.RunMatches.String())
		}
		if e.UnknownWhen != nil {
			checks = append(checks, e.UnknownWhen.String())
		}
	}
	var assignments []string
	for name, value := range env {
		if slices.ContainsFunc(checks, func(check string) bool { return namesVariable(check, name) }) {
			assignments = append(assignments, name+"="+value+" ")
		}
	}
	slices.Sort(assignments)
	return strings.Join(assignments, "")
}

// namesVariable reports whether a check reads name=, so CONFIG is not TRIVY_CONFIG.
func namesVariable(check, name string) bool {
	for rest := check; ; {
		i := strings.Index(rest, name+"=")
		if i < 0 {
			return false
		}
		if before := rest[:i]; before == "" || strings.HasSuffix(before, `\b`) || !isWordByte(before[len(before)-1]) {
			return true
		}
		rest = rest[i+len(name):]
	}
}

func isWordByte(b byte) bool {
	return b == '_' || '0' <= b && b <= '9' || 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}

func exitsZero(check *rules.ExitsZeroUnless, commands []string, configs map[string]bool) (Verdict, bool) {
	if check == nil || len(commands) == 0 {
		return "", false
	}
	if check.Never {
		return Advisory, true
	}
	fails := func(command string) bool {
		// The mark follows any env: assignments written before it.
		return check.RunMatches != nil && check.RunMatches.MatchString(command) || check.HookRewrites &&
			shell.Assigns(command, strings.TrimSpace(wrapper.HookMark))
	}
	if slices.ContainsFunc(commands, fails) {
		return "", false
	}
	unclear := func(command string) bool {
		return runtimeExpression.MatchString(command) || check.UnknownWhen != nil && check.UnknownWhen.MatchString(command)
	}
	if slices.ContainsFunc(commands, unclear) || slices.ContainsFunc(check.ConfigFiles, func(name string) bool { return configs[name] }) {
		return Unknown, true
	}
	return Advisory, true
}

func gradeTriggers(artifact *models.Artifact) Verdict {
	// No triggers captured is not a workflow that runs on nothing: the GitLab
	// and CircleCI parsers record none at all.
	if len(artifact.Triggers) == 0 {
		return Unknown
	}

	gates, unclear, runs := false, false, false
	for _, trigger := range artifact.Triggers {
		switch {
		case !gatingEvents[trigger.Event] && trigger.Event == "push":
			runs = true
		case !gatingEvents[trigger.Event]:
		case closedOnly(trigger):
			runs = true
		case !coversDefaultBranch(trigger, artifact.DefaultBranch):
			unclear = true
		default:
			gates = true
		}
	}

	switch {
	case gates:
		return Enforcing
	case unclear:
		return Unknown
	case runs:
		return Partial
	default:
		return Advisory
	}
}

// reviewTypes are the pull request activity types that run on the changes
// themselves; GitHub's default is all three. A trigger on closed alone runs
// once the change has merged, like a push.
var reviewTypes = []string{"opened", "synchronize", "reopened"}

func closedOnly(trigger models.Trigger) bool {
	return trigger.Event != "merge_group" && len(trigger.Types) > 0 &&
		!slices.ContainsFunc(trigger.Types, func(t string) bool { return slices.Contains(reviewTypes, t) })
}

// defaultBranches stand for the default branch when it could not be read:
// the names it takes in practice (cli/cli and kafka use trunk).
var defaultBranches = []string{"main", "master", "trunk", "develop"}

// coversDefaultBranch reports whether a pull request trigger's branch filters
// admit the default branch. Unread, it is one of defaultBranches, or only
// those the filters name, if they name any; a filter that leaves them all
// out may cover the default branch or may not.
func coversDefaultBranch(trigger models.Trigger, defaultBranch string) bool {
	candidates := []string{defaultBranch}
	if defaultBranch == "" {
		candidates = defaultBranches
		named := slices.DeleteFunc(slices.Clone(candidates), func(branch string) bool {
			return !slices.ContainsFunc(append(slices.Clone(trigger.Branches), trigger.IgnoredBranches...), func(p string) bool {
				return strings.TrimPrefix(p, "!") == branch
			})
		})
		if len(named) > 0 {
			candidates = named
		}
	}
	for _, branch := range candidates {
		if (len(trigger.Branches) == 0 || branchFilter(trigger.Branches, branch)) &&
			!branchFilter(trigger.IgnoredBranches, branch) {
			return true
		}
	}
	return false
}

// branchFilter applies GitHub's branch patterns in order: * stops at a
// slash, ** does not, and a pattern starting with ! excludes what the ones
// before it included.
func branchFilter(patterns []string, branch string) bool {
	matched := false
	for _, pattern := range patterns {
		negated := strings.HasPrefix(pattern, "!")
		glob := strings.TrimPrefix(pattern, "!")
		expr := strings.NewReplacer(".", `\.`, "**", ".*", "*", "[^/]*").Replace(glob)
		if re, err := regexp.Compile("^" + expr + "$"); err == nil && re.MatchString(branch) {
			matched = !negated
		}
	}
	return matched
}

// Supply chain tools record and sign what ships rather than look for
// something to block, so their path is the one that publishes: a release, a
// push, a tag or a workflow chained after one. Running there is enforcing. A
// manual run may be the release, which the file cannot tell, so it is
// unknown; only a schedule is detached from what ships.
var shippingEvents = map[string]bool{
	"release":      true,
	"push":         true,
	"tag":          true,
	"workflow_run": true,
}

func gradeShipping(artifact *models.Artifact) Verdict {
	if len(artifact.Triggers) == 0 {
		return Unknown
	}
	verdict := Advisory
	for _, trigger := range artifact.Triggers {
		switch {
		case shippingEvents[trigger.Event] || gatingEvents[trigger.Event]:
			return Enforcing
		case trigger.Event == "workflow_dispatch":
			verdict = Unknown
		}
	}
	return verdict
}

// gated holds a control that runs on pull requests to the merge settings: it
// blocks a merge only if a check of its job is required. A match on the
// workflow's name stands for every job in it.
func gated(a Assessment, finding *matcher.Finding, merge *Merge) Assessment {
	if merge == nil || finding.Category == string(models.SupplyChain) {
		return a
	}
	if a.Verdict == Advisory && scannedOnPullRequests(finding, merge.Scanned) {
		a.Verdict, a.Repair = Enforcing, ""
		return a
	}
	required := merge.Required
	if required == nil || a.Verdict != Enforcing {
		return a
	}
	jobs := finding.Artifact.Jobs
	if finding.Job != nil {
		jobs = []*models.Job{finding.Job}
	}
	var checked string
	unclear := false
	for _, job := range jobs {
		if job.Check == "" {
			continue
		}
		if blocks(job, finding.Artifact.Jobs, required, map[string]bool{}) {
			return a
		}
		if job.UnnamedCheck() {
			unclear = true
		} else {
			checked = cmp.Or(checked, utils.Truncate(job.Check, maxQuoted))
		}
	}
	switch {
	case unclear:
		a.Verdict = Unknown
	case checked != "":
		a.Verdict, a.Reason = Partial, NotRequired
		a.Repair = fmt.Sprintf("require the `%s` check in the default branch's ruleset or branch protection", checked)
	}
	return a
}

// blocks reports whether a job holds back a merge itself or through a job
// that needs it: a required gate job that waits on the real ones and fails
// unless they all succeeded.
// scannedOnPullRequests: alerts on every pull request block even a step that cannot fail.
func scannedOnPullRequests(finding *matcher.Finding, scanned Required) bool {
	if scanned == nil || gradeTriggers(finding.Artifact) != Enforcing {
		return false
	}
	jobs := finding.Artifact.Jobs
	if finding.Job != nil {
		jobs = []*models.Job{finding.Job}
	}
	return slices.ContainsFunc(jobs, func(job *models.Job) bool { return !job.Manual && scanned(job) })
}

func blocks(job *models.Job, jobs []*models.Job, required Required, seen map[string]bool) bool {
	if required(job) {
		return true
	}
	seen[job.Name] = true
	for _, other := range jobs {
		if !seen[other.Name] && slices.Contains(other.Needs, job.Name) && blocks(other, jobs, required, seen) {
			return true
		}
	}
	return false
}

func stronger(a, b Verdict) bool {
	return strength[a] > strength[b]
}

// Worse reports whether a protects less than b.
func Worse(a, b Verdict) bool {
	return strength[a] < strength[b]
}

// Weakened reports whether a verdict is worth reporting as a weakness. Unknown
// is excluded: not knowing is not a finding.
func Weakened(verdict Verdict) bool {
	return verdict == Advisory || verdict == Partial
}

// retries maps the finding of a step that retries another to that step's own,
// when both run the same tool.
func retries(findings []*matcher.Finding) map[*matcher.Finding]*matcher.Finding {
	type control struct {
		category, rule, tool string
		job                  *models.Job
	}
	found := map[control]*matcher.Finding{}
	for _, f := range findings {
		if f != nil && f.Job != nil {
			found[control{f.Category, f.RuleID, f.Tool, f.Job}] = f
		}
	}
	previous := map[*matcher.Finding]*matcher.Finding{}
	for _, f := range findings {
		if f == nil || f.Job == nil || f.Job.Retries == nil {
			continue
		}
		if retried := found[control{f.Category, f.RuleID, f.Tool, f.Job.Retries}]; retried != nil {
			previous[f] = retried
		}
	}
	return previous
}

// gradeAttempts judges a step together with the attempts it retries, as one
// control. A retry runs whenever the attempt before it fails, so its if: skips
// nothing, and only the last attempt's continue-on-error counts. The weakest
// attempt decides: one that passes on findings is never retried.
func gradeAttempts(last *matcher.Finding, previous map[*matcher.Finding]*matcher.Finding) (Verdict, string) {
	var verdict Verdict
	var repair string
	for f := last; f != nil; f = previous[f] {
		attempt := *f
		if f != last || previous[f] != nil {
			job := *f.Job
			job.ContinueOnError = job.ContinueOnError && f == last
			if previous[f] != nil {
				job.If = ""
			}
			attempt.Job = &job
		}
		if v, r := grade(&attempt); f == last || Worse(v, verdict) {
			verdict, repair = v, r
		}
	}
	return verdict, repair
}

// eachControl visits every finding with its own assessment, a step and the
// attempts it retries as one.
func eachControl(findings []*matcher.Finding, merge *Merge, visit func(*matcher.Finding, Assessment)) {
	previous := retries(findings)
	retried := make(map[*matcher.Finding]bool, len(previous))
	for _, finding := range previous {
		retried[finding] = true
	}
	for _, finding := range findings {
		if finding == nil || retried[finding] {
			continue
		}
		verdict, repair := gradeAttempts(finding, previous)
		candidate := Assessment{Verdict: verdict, Location: finding.Location, Repair: repair,
			AddTool: verdict == Advisory && finding.Artifact != nil && finding.Artifact.OutsidePipeline}
		if finding.Artifact != nil && finding.Artifact.Disabled {
			candidate.Reason = TurnedOff
		} else {
			candidate = gated(candidate, finding, merge)
		}
		if reason := missedCode(finding); reason != "" && candidate.Verdict == Enforcing {
			candidate.Verdict, candidate.Reason, candidate.Repair = Partial, reason, ""
		}
		candidate = buildSettings(candidate, finding)
		visit(finding, candidate)
	}
}

// ByCategory keeps the strongest verdict for each category, and each tool's.
func ByCategory(findings []*matcher.Finding, merge *Merge) map[string]Assessment {
	best := make(map[string]Assessment)
	tools := make(map[string]map[string]*Tool)
	eachControl(findings, merge, func(finding *matcher.Finding, candidate Assessment) {
		addTool(tools, finding, candidate.Verdict)
		// Of two equal verdicts, one in the pipeline has the smaller repair.
		if current, seen := best[finding.Category]; seen && !stronger(candidate.Verdict, current.Verdict) &&
			(candidate.Verdict != current.Verdict || candidate.AddTool || !current.AddTool) {
			return
		}
		best[finding.Category] = candidate
	})
	for category, assessment := range best {
		assessment.Tools = sortTools(tools[category])
		best[category] = assessment
	}
	return best
}

// buildSettings weakens a control whose build files let its failures pass.
func buildSettings(a Assessment, finding *matcher.Finding) Assessment {
	rule, job := finding.Rule, finding.Job
	if a.Verdict == Advisory || rule == nil || rule.BuildSetting == "" || job == nil ||
		finding.Artifact == nil || finding.Artifact.BuildFiles == nil {
		return a
	}
	matches := func(command string) bool { return len(matcher.Commands(command, rule)) > 0 }
	dir, run, ok := buildRun(job, matches)
	if !ok {
		return a
	}
	check := finding.Artifact.BuildFiles.Check(rule.BuildSetting, dir, run, matches)
	// A setting that stops every failure outweighs any other verdict; one that
	// stops some only matters to a control otherwise enforcing.
	if verdict := Verdict(check.Verdict); verdict == Advisory || verdict != "" && a.Verdict == Enforcing {
		a.Verdict, a.Reason, a.Repair = verdict, check.Reason, check.Repair
	}
	return a
}

// buildRun is the script whose build files are read and the directory it
// starts in. It is false when a wrapper runs a matching command in another
// directory, as make -C does, beside other commands of the step.
func buildRun(job *models.Job, matches func(string) bool) (string, string, bool) {
	home := path.Clean("./" + filepath.ToSlash(job.WorkingDirectory))
	var away []string
	for _, followed := range job.Followed {
		var dirs []string
		for i, dir := range followed.Dirs {
			if matches(followed.Expansion[i]) {
				dirs = append(dirs, dir)
			}
		}
		if !slices.ContainsFunc(dirs, func(dir string) bool { return dir != home }) {
			continue
		}
		// A step that is only the wrapper is read as what it expands to.
		expansion := strings.Join(followed.Expansion, "\n")
		written, whole := strings.CutSuffix(job.Run, "\n"+expansion)
		if whole && strings.TrimSpace(written) == strings.TrimSpace(followed.Command) && len(slices.Compact(dirs)) == 1 {
			return dirs[0], expansion, true
		}
		away = append(away, dirs...)
	}
	return job.WorkingDirectory, job.RuleRunFor(matches), len(away) == 0
}

var languageFlag = regexp.MustCompile(`(?i)--language[= ](\S+)`)

// missedCode explains a run whose --language flags analyse none of the
// repository's languages that its rule could. A name the rule doesn't list
// may be code zanadir can't detect, so it covers the repository.
func missedCode(finding *matcher.Finding) string {
	rule, job := finding.Rule, finding.Job
	if rule == nil || len(rule.Languages) == 0 || job == nil || finding.Artifact == nil {
		return ""
	}
	var named, covered []string
	for _, command := range matcher.Commands(matcher.RuleRun(job, rule), rule) {
		for _, flag := range languageFlag.FindAllStringSubmatch(command, -1) {
			for _, name := range strings.Split(strings.ToLower(flag[1]), ",") {
				analysed, known := rule.Languages[name]
				if !known {
					return ""
				}
				named, covered = append(named, name), append(covered, analysed...)
			}
		}
	}
	analysable := slices.Concat(slices.Collect(maps.Values(rule.Languages))...)
	var missed []string
	for _, language := range finding.Artifact.Languages {
		if slices.Contains(covered, language) {
			return ""
		}
		if slices.Contains(analysable, language) {
			missed = append(missed, language)
		}
	}
	if len(named) == 0 || len(missed) == 0 {
		return ""
	}
	return fmt.Sprintf("%s analyses only %s; the %s code detected from repository manifests is not scanned",
		cmp.Or(finding.Tool, finding.RuleID), strings.Join(sortedUnique(named), ", "), strings.Join(sortedUnique(missed), ", "))
}

// Tool is one tool behind a category: its strongest verdict and the files it
// runs in.
type Tool struct {
	Name      string
	Verdict   Verdict
	Locations []string
	// Ecosystems limits SCA coverage to the strongest occurrences of this tool.
	// Empty means unrestricted; other categories do not use this metadata.
	Ecosystems []string
}

// addTool files a finding under its tool, one entry per name whatever the
// rule or case.
func addTool(tools map[string]map[string]*Tool, finding *matcher.Finding, verdict Verdict) {
	name := cmp.Or(finding.Tool, finding.RuleID)
	byName := tools[finding.Category]
	if byName == nil {
		byName = make(map[string]*Tool)
		tools[finding.Category] = byName
	}
	key := strings.ToLower(name)
	tool := byName[key]
	var ecosystems []string
	if finding.Category == string(models.SCA) && finding.Rule != nil {
		ecosystems = finding.Rule.Ecosystems
	}
	if finding.Category == string(models.SCA) && finding.Job != nil && finding.Job.Ecosystems != nil {
		ecosystems = finding.Job.Ecosystems
	}
	if tool == nil {
		tool = &Tool{Name: name, Verdict: verdict, Ecosystems: sortedUnique(ecosystems)}
		byName[key] = tool
	} else if stronger(verdict, tool.Verdict) {
		tool.Verdict = verdict
		tool.Ecosystems = sortedUnique(ecosystems)
	} else if verdict == tool.Verdict && len(tool.Ecosystems) > 0 {
		if len(ecosystems) == 0 {
			tool.Ecosystems = nil
		} else {
			tool.Ecosystems = sortedUnique(append(slices.Clone(tool.Ecosystems), ecosystems...))
		}
	}
	if finding.Location != "" && !slices.Contains(tool.Locations, finding.Location) {
		tool.Locations = append(tool.Locations, finding.Location)
	}
}

// sortTools puts the tools that decide a verdict first, then the rest by name.
func sortTools(byName map[string]*Tool) []Tool {
	list := make([]Tool, 0, len(byName))
	for _, tool := range byName {
		slices.Sort(tool.Locations)
		list = append(list, *tool)
	}
	slices.SortFunc(list, func(a, b Tool) int {
		if a.Verdict != b.Verdict {
			return strength[b.Verdict] - strength[a.Verdict]
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return list
}
