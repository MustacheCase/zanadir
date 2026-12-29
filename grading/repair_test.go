package grading

import (
	"maps"
	"regexp"
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/matcher"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/rules"
)

func TestRepairs(t *testing.T) {
	pullRequest := []models.Trigger{{Event: "pull_request"}}
	trivy := &rules.Rule{
		ID:       "trivy-rule",
		Regex:    regexp.MustCompile(`\btrivy\s+fs\b`),
		Weakened: []rules.WeakenedWhen{{RunMatches: regexp.MustCompile(`--exit-code[= ]+0+\b`), Verdict: "advisory"}},
		ExitsZero: &rules.ExitsZeroUnless{
			RunMatches: regexp.MustCompile(`--exit-code[= ]+0*[1-9]`),
			FailWith:   "--exit-code 1",
		},
	}
	noFlag := &rules.Rule{
		ID:       "acme-rule",
		Regex:    regexp.MustCompile(`\bacme\b`),
		Weakened: []rules.WeakenedWhen{{RunMatches: regexp.MustCompile(`--warn-only`), Verdict: "advisory"}, {Input: "soft_fail", Equals: "true", Verdict: "advisory"}},
	}
	action := &rules.Rule{
		ID:        "acme-action-rule",
		ApplyOn:   []string{rules.FieldJobPackage},
		Regex:     regexp.MustCompile(`^acme/action$`),
		ExitsZero: &rules.ExitsZeroUnless{Input: "args", RunMatches: regexp.MustCompile(`--fail\b`), FailWith: "--fail"},
	}
	toggle := &rules.Rule{
		ID:        "toggle-rule",
		ApplyOn:   []string{rules.FieldJobPackage},
		Regex:     regexp.MustCompile(`^acme/toggle$`),
		ExitsZero: &rules.ExitsZeroUnless{Input: "fail", RunMatches: regexp.MustCompile(`^true$`), FailWith: "true"},
	}
	both := []string{rules.FieldJobPackage, rules.FieldJobRun}
	toggleRun := &rules.Rule{ID: "toggle-run", ApplyOn: both, Regex: regexp.MustCompile(`\bacme\b`), ExitsZero: &rules.ExitsZeroUnless{Input: "fail", RunMatches: regexp.MustCompile(`\bcheck\b|^true$`), FailWith: "true"}}
	actionRun := &rules.Rule{ID: "action-run", ApplyOn: both, Regex: regexp.MustCompile(`\bacme\b`), ExitsZero: &rules.ExitsZeroUnless{Input: "args", RunMatches: regexp.MustCompile(`--fail\b`), FailWith: "--fail"}}
	separate := &rules.Rule{ID: "separate", ApplyOn: []string{rules.FieldJobPackage}, Regex: regexp.MustCompile(`^acme/scan$`), ExitsZero: &rules.ExitsZeroUnless{Input: "test", RunMatches: regexp.MustCompile(`^true$`), FailWith: "true", SeparateStep: true}}
	never := &rules.Rule{ID: "never", ApplyOn: []string{rules.FieldJobPackage}, Regex: regexp.MustCompile(`^acme/never$`), ExitsZero: &rules.ExitsZeroUnless{Never: true}}

	at := func(location string, triggers []models.Trigger, job *models.Job, rule *rules.Rule) *matcher.Finding {
		f := finding(triggers, job)
		f.Artifact.Location, f.Rule, f.Tool = location, rule, "Acme"
		return f
	}
	gh := ".github/workflows/ci.yml"
	tests := []struct {
		name    string
		finding *matcher.Finding
		want    string
	}{
		{"enforcing needs nothing", at(gh, pullRequest, &models.Job{}, nil), ""},
		{"a disabled workflow is enabled", func() *matcher.Finding {
			f := at(gh, pullRequest, &models.Job{}, nil)
			f.Artifact.Disabled = true
			return f
		}(), "enable the workflow in the repository's Actions settings"},
		{"a dependency bot needs a scanner in the pipeline", func() *matcher.Finding {
			f := at(".github/dependabot.yml", nil, nil, nil)
			f.Artifact.OutsidePipeline = true
			return f
		}(), "add a scanner that runs on pull requests: Acme proposes updates but cannot block a merge"},
		{"GitHub continue-on-error", at(gh, pullRequest, &models.Job{ContinueOnError: true}, nil), "remove `continue-on-error: true` from the step"},
		{"GitLab allow_failure", at(".gitlab-ci.yml", nil, &models.Job{ContinueOnError: true}, nil), "remove `allow_failure: true` from the job"},
		{"Azure continueOnError", at("azure-pipelines.yml", nil, &models.Job{ContinueOnError: true}, nil), "remove `continueOnError: true` from the step"},
		{"Bitbucket after-script", at("bitbucket-pipelines.yml", nil, &models.Job{ContinueOnError: true}, nil), "move the command from `after-script` into `script`: an after-script failure never fails the step"},
		{"Jenkins catchError", at("Jenkinsfile", nil, &models.Job{ContinueOnError: true}, nil), "remove the `catchError` that sets the build result to SUCCESS"},
		{"another platform", at(".circleci/config.yml", nil, &models.Job{ContinueOnError: true}, nil), "stop the step from passing when the tool fails"},
		{"a discarded exit status", at(gh, pullRequest, &models.Job{Run: "trivy fs --exit-code 1 . || true"}, trivy), "let Acme's exit status fail the step: drop the `|| …` or the `if` that discards it"},
		{"GitLab manual", at(".gitlab-ci.yml", nil, &models.Job{Manual: true}, nil), "remove `when: manual` so it runs in every merge request pipeline"},
		{"Bitbucket manual", at("bitbucket-pipelines.yml", nil, &models.Job{Manual: true}, nil), "remove `trigger: manual` so it runs on every pull request"},
		{"other manual", at("ci.yml", nil, &models.Job{Manual: true}, nil), "run it automatically on every pull request, not only when somebody starts it"},
		{"a missing fail flag", at(gh, pullRequest, &models.Job{Run: "trivy fs ."}, trivy), "add `--exit-code 1` to the Acme command"},
		{"a weakening flag swapped for the fail flag", at(gh, pullRequest, &models.Job{Run: "trivy fs --exit-code 0 ."}, trivy), "replace `--exit-code 0` with `--exit-code 1` in the Acme command"},
		{"a weakening flag with no fail flag", at(gh, pullRequest, &models.Job{Run: "acme --warn-only"}, noFlag), "remove `--warn-only` from the Acme command"},
		{"a weakening input", at(gh, pullRequest, &models.Job{Package: "acme/acme", With: map[string]string{"soft_fail": "True"}}, noFlag), "remove `soft_fail: True` from the step"},
		{"an action that takes the flag as an input", at(gh, pullRequest, &models.Job{Package: "aquasecurity/trivy-action", Run: "trivy fs --exit-code 0 ."}, trivy), "set `exit-code: 1` on the step"},
		{"an action that takes extra arguments", at(gh, pullRequest, &models.Job{Package: "pre-commit/action", Run: "trivy fs ."}, trivy), "add `--exit-code 1` to the step's `extra_args`"},
		{"an action with no input for the flag", at(gh, pullRequest, &models.Job{Package: "acme/wrapper", Run: "trivy fs ."}, trivy), "make the step pass `--exit-code 1` to Acme"},
		{"an action passing a weakening flag", at(gh, pullRequest, &models.Job{Package: "acme/wrapper", Run: "acme --warn-only"}, noFlag), "stop the step passing `--warn-only` to Acme"},
		{"a missing argument input", at(gh, pullRequest, &models.Job{Package: "acme/action"}, action), "set `args: --fail` on the step"},
		{"an argument input without the flag", at(gh, pullRequest, &models.Job{Package: "acme/action", With: map[string]string{"args": "-v"}}, action), "set `args: -v --fail` on the step"},
		{"a toggle input", at(gh, pullRequest, &models.Job{Package: "acme/toggle", With: map[string]string{"fail": "false"}}, toggle), "set `fail: true` on the step"},
		{"an input value is not added to a command", at(gh, pullRequest, &models.Job{Run: "acme report"}, toggleRun), ""},
		{"an input flag is added to a command", at(gh, pullRequest, &models.Job{Run: "acme report"}, actionRun), "add `--fail` to the Acme command"},
		{"an input that replaces the scan goes on a second step", at(gh, pullRequest, &models.Job{Package: "acme/scan"}, separate), "add a second `acme/scan` step with `test: true` after this one"},
		{"a tool that never fails", at(gh, pullRequest, &models.Job{Package: "acme/never"}, never), ""},
		{"an unknown verdict is not repaired", at(gh, pullRequest, &models.Job{Run: "trivy fs --exit-code ${{ inputs.code }} ."}, trivy), ""},
		{"GitHub push only", at(gh, []models.Trigger{{Event: "push"}}, &models.Job{}, nil), "run it on pull requests: add `pull_request` to the workflow's `on:`, or move the step to a workflow that has it"},
		{"Azure push only", at("azure-pipelines.yml", []models.Trigger{{Event: "push"}}, &models.Job{}, nil), "run it on pull requests: add a `pr:` trigger to the pipeline"},
		{"Bitbucket branch only", at("bitbucket-pipelines.yml", []models.Trigger{{Event: "push"}}, &models.Job{}, nil), "run it under `pull-requests:` so it checks changes before they merge"},
		{"a tool that does not run on pull requests", at(gh, []models.Trigger{{Event: "push"}}, &models.Job{}, &rules.Rule{ID: "scorecard", NoPullRequests: true}), ""},
		{"another platform's schedule", at("ci.yml", []models.Trigger{{Event: "schedule"}}, &models.Job{}, nil), "run it on pull requests so it checks changes before they merge"},
		{"a workflow name match whose jobs may all fail", at(gh, pullRequest, nil, nil), "remove `continue-on-error: true` from its jobs"},
	}
	tests[len(tests)-1].finding.Artifact.Jobs = []*models.Job{{ContinueOnError: true}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, got := grade(tt.finding); got != tt.want {
				t.Errorf("repair = %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("supply chain on a schedule", func(t *testing.T) {
		f := at(gh, []models.Trigger{{Event: "schedule"}}, &models.Job{}, nil)
		f.Category = string(models.SupplyChain)
		if _, got := grade(f); got != "run it on releases or pushes to the default branch, not only on a schedule" {
			t.Errorf("repair = %q", got)
		}
	})
}

func TestByCategoryRepairsFollowTheVerdict(t *testing.T) {
	optional := &models.Job{Name: "lint", Check: "lint"}
	f := finding([]models.Trigger{{Event: "pull_request"}}, optional)
	notRequired := func(*models.Job) bool { return false }
	got := ByCategory([]*matcher.Finding{f}, &Merge{Required: notRequired})[f.Category]
	if want := "require the `lint` check in the default branch's ruleset or branch protection"; got.Repair != want {
		t.Errorf("repair = %q, want %q", got.Repair, want)
	}

	advisory := finding([]models.Trigger{{Event: "pull_request"}}, &models.Job{ContinueOnError: true})
	scanned := func(*models.Job) bool { return true }
	if got := ByCategory([]*matcher.Finding{advisory}, &Merge{Scanned: scanned})[advisory.Category]; got.Verdict != Enforcing || got.Repair != "" {
		t.Errorf("code scanning alerts gate it, so nothing to repair: %+v", got)
	}

	semgrep := &rules.Rule{ID: "semgrep", Regex: regexp.MustCompile(`\bsemgrep\b`), Languages: map[string][]string{"python": {"Python"}, "go": {"Go"}}}
	missed := finding([]models.Trigger{{Event: "pull_request"}}, &models.Job{Run: "semgrep ci --language python"})
	missed.Rule, missed.Artifact.Languages = semgrep, []string{"Go"}
	if got := ByCategory([]*matcher.Finding{missed}, nil)[missed.Category]; got.Verdict != Partial || got.Repair != "" {
		t.Errorf("missed languages have no one-line repair: %+v", got)
	}
}

// Of two advisory controls, the one in the pipeline is repaired: changing
// its step is smaller than adding a tool beside a bot.
func TestByCategoryPrefersARepairInThePipeline(t *testing.T) {
	bot := finding(nil, nil)
	bot.Artifact.OutsidePipeline, bot.Location = true, ".github/dependabot.yml"
	step := finding([]models.Trigger{{Event: "pull_request"}}, &models.Job{ContinueOnError: true})
	step.Location = "ci.yml"
	for _, order := range [][]*matcher.Finding{{bot, step}, {step, bot}} {
		got := ByCategory(order, nil)[bot.Category]
		if got.Location != "ci.yml" || got.AddTool {
			t.Errorf("got %+v, want the step's repair", got)
		}
	}
	if got := ByCategory([]*matcher.Finding{bot}, nil)[bot.Category]; !got.AddTool {
		t.Errorf("a bot alone needs a tool: %+v", got)
	}
}

// The repairs fix prints are tried on the real catalogue: each turns the
// category enforcing.
func TestRepairsMakeTheCatalogueEnforcing(t *testing.T) {
	service, err := rules.NewRulesService()
	if err != nil {
		t.Fatal(err)
	}
	assess := func(job *models.Job) map[string]Assessment {
		artifact := &models.Artifact{Location: ".github/workflows/ci.yml", Triggers: []models.Trigger{{Event: "pull_request"}}, Jobs: []*models.Job{job}}
		var findings []*matcher.Finding
		for _, category := range models.CategoryTitles {
			findings = append(findings, matcher.NewMatchService().Match([]*models.Artifact{artifact}, service.GetCategoryRules(category))...)
		}
		return ByCategory(findings, nil)
	}

	jobs := []*models.Job{
		{Run: "trivy fs ."},
		{Run: "trivy fs --exit-code 0 ."},
		{Run: "trivy config ."},
		{Run: "grype dir:."},
		{Run: "trufflehog filesystem ."},
		{Run: "semgrep scan --config auto"},
		{Run: "opengrep scan --config auto"},
		{Run: "cppcheck src"},
		{Run: "kubescape scan ."},
		{Run: "guarddog pypi verify requirements.txt"},
		{Run: "polaris audit --audit-path ."},
		{Run: "pre-commit run"},
		{Run: "periphery scan"},
		{Run: "license-checker --production"},
		{Run: "trivy fs . --exit-code 1 || true"},
		{Run: "trivy fs --exit-code 1 .", ContinueOnError: true},
		{Package: "zizmorcore/zizmor-action", With: map[string]string{"advanced-security": "true"}},
		{Package: "terraform-docs/gh-actions"},
		{Package: "benchmark-action/github-action-benchmark", With: map[string]string{"fail-on-alert": "false"}},
		{Package: "oasdiff/oasdiff-action/breaking", With: map[string]string{"fail-on": ""}},
		{Package: "bridgecrewio/checkov-action", With: map[string]string{"soft_fail": "true"}},
		{Run: "dockle myapp:latest"},
		{Package: "fossas/fossa-action", With: map[string]string{"api-key": "x"}},
		{Package: "hashgraph-online/ai-plugin-scanner-action", With: map[string]string{"fail_on_severity": "none"}},
		{Package: "github/gh-actions-lock", With: map[string]string{"args": "--relock"}},
	}
	for _, job := range jobs {
		name := job.Run + job.Package
		t.Run(name, func(t *testing.T) {
			before := assess(job)
			weakened := 0
			for category, a := range before {
				if !Weakened(a.Verdict) {
					continue
				}
				weakened++
				if a.Repair == "" {
					t.Fatalf("%s is %s with no repair", category, a.Verdict)
				}
				fixed := apply(t, job, a.Repair)
				if after := assess(fixed)[category]; after.Verdict != Enforcing {
					t.Errorf("%s after %q is %s, want enforcing", category, a.Repair, after.Verdict)
				}
			}
			if weakened == 0 {
				t.Fatalf("nothing weakened to repair: %+v", before)
			}
		})
	}
}

var (
	addFlag     = regexp.MustCompile("^add `([^`]+)` to the .+ command$")
	replaceFlag = regexp.MustCompile("^replace `([^`]+)` with `([^`]+)` in the .+ command$")
	setInput    = regexp.MustCompile("^set `([^`:]+): ([^`]*)` on the step$")
	removeInput = regexp.MustCompile("^remove `([^`:]+): [^`]*` from the step$")
	swallowed   = regexp.MustCompile("exit status fail the step")
	secondStep  = regexp.MustCompile("^add a second `([^`]+)` step with `([^`:]+): ([^`]*)` after this one$")
)

// apply makes the change a repair describes, as a user would.
func apply(t *testing.T, job *models.Job, repair string) *models.Job {
	t.Helper()
	fixed := *job
	fixed.With = maps.Clone(job.With)
	if fixed.With == nil {
		fixed.With = map[string]string{}
	}
	switch {
	case repair == "remove `continue-on-error: true` from the step":
		fixed.ContinueOnError = false
	case swallowed.MatchString(repair):
		fixed.Run = strings.TrimSuffix(fixed.Run, " || true")
	case addFlag.MatchString(repair):
		fixed.Run += " " + addFlag.FindStringSubmatch(repair)[1]
	case replaceFlag.MatchString(repair):
		m := replaceFlag.FindStringSubmatch(repair)
		fixed.Run = strings.Replace(fixed.Run, m[1], m[2], 1)
	case setInput.MatchString(repair):
		m := setInput.FindStringSubmatch(repair)
		fixed.With[m[1]] = m[2]
	case secondStep.MatchString(repair):
		m := secondStep.FindStringSubmatch(repair)
		return &models.Job{Package: m[1], With: map[string]string{m[2]: m[3]}}
	case removeInput.MatchString(repair):
		delete(fixed.With, removeInput.FindStringSubmatch(repair)[1])
	default:
		t.Fatalf("cannot apply %q", repair)
	}
	return &fixed
}

// A repair repeats an input's value or a check's name from the repository,
// so only so much of it.
func TestRepairsBoundWhatTheyRepeat(t *testing.T) {
	action := &rules.Rule{
		ID: "acme-action-rule", ApplyOn: []string{rules.FieldJobPackage}, Regex: regexp.MustCompile(`^acme/action$`),
		ExitsZero: &rules.ExitsZeroUnless{Input: "args", RunMatches: regexp.MustCompile(`--fail\b`), FailWith: "--fail"},
	}
	f := finding([]models.Trigger{{Event: "pull_request"}}, &models.Job{Package: "acme/action", With: map[string]string{"args": strings.Repeat("-v ", 1000)}})
	f.Rule = action
	if _, repair := grade(f); len(repair) > 200 || !strings.Contains(repair, "…") {
		t.Errorf("repair = %q", repair)
	}

	long := strings.Repeat("c", 1000)
	job := finding([]models.Trigger{{Event: "pull_request"}}, &models.Job{Name: long, Check: long})
	got := ByCategory([]*matcher.Finding{job}, &Merge{Required: func(*models.Job) bool { return false }})[job.Category]
	if len(got.Repair) > 250 || !strings.Contains(got.Repair, "…") {
		t.Errorf("repair = %q", got.Repair)
	}
}
