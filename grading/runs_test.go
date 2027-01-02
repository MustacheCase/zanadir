package grading

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/MustacheCase/zanadir/matcher"
	"github.com/MustacheCase/zanadir/models"
	"github.com/MustacheCase/zanadir/rules"
)

func TestWeakenedRuns(t *testing.T) {
	run := func(verdict Verdict, location, job, command string) Run {
		return Run{Verdict: verdict, Location: location, Job: job, Command: command}
	}
	lint, other := run(Enforcing, "ci.yml", "lint", "ruff check"), run(Enforcing, "ci.yml", "format", "ruff format")
	weak := run(Advisory, "ci.yml", "lint", "ruff check")
	nightly := run(Advisory, "nightly.yml", "nightly", "ruff check --preview")
	for _, tt := range []struct {
		name           string
		was, now, want []Run
	}{
		{"unchanged", []Run{lint, other, nightly}, []Run{lint, other, nightly}, nil},
		{"weakened", []Run{lint, other}, []Run{weak, other}, []Run{weak}},
		{"to unknown", []Run{lint, other}, []Run{run(Unknown, "ci.yml", "lint", "ruff check"), other}, nil},
		{"one of two identical steps", []Run{lint, lint}, []Run{lint, weak}, []Run{weak}},
		{"weakened by a flag", []Run{lint, other}, []Run{run(Advisory, "ci.yml", "lint", "ruff check --exit-zero"), other},
			[]Run{run(Advisory, "ci.yml", "lint", "ruff check --exit-zero")}},
		{"weakened and moved", []Run{lint, other}, []Run{run(Partial, "new.yml", "x", "ruff check"), other},
			[]Run{run(Partial, "new.yml", "x", "ruff check")}},
		{"the same command in two files", []Run{lint, run(Enforcing, "b.yml", "lint", "ruff check")},
			[]Run{lint, run(Advisory, "b.yml", "lint", "ruff check")}, []Run{run(Advisory, "b.yml", "lint", "ruff check")}},
		{"file renamed", []Run{lint, other, nightly}, []Run{run(Enforcing, "new.yml", "lint", "ruff check"), other, run(Advisory, "new.yml", "nightly", "ruff check --preview")}, nil},
		{"removed beside an unrelated advisory step", []Run{lint, other}, []Run{other, nightly}, nil},
		{"advisory copy added", []Run{lint}, []Run{lint, weak}, nil},
		{"replaced in its job", []Run{lint}, []Run{run(Enforcing, "ci.yml", "lint", "ruff check --fix"), weak}, nil},
		{"no more than were lost", []Run{lint, other}, []Run{other, weak, weak}, []Run{weak}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			was, now := append([]Run{}, tt.was...), append([]Run{}, tt.now...)
			assert.Equal(t, tt.want, WeakenedRuns(tt.was, tt.now))
			assert.Equal(t, was, tt.was, "was is left alone")
			assert.Equal(t, now, tt.now, "now is left alone")
		})
	}
}

// Two rules matching one step are one run, with the stronger verdict, and a
// match on the workflow's name is identified by it.
func TestRuns(t *testing.T) {
	artifact := &models.Artifact{Name: "Lint", Location: "ci.yml", Triggers: []models.Trigger{{Event: "pull_request"}}}
	step := &models.Job{Name: "lint", Package: "owner/lint", ContinueOnError: true}
	gates := &models.Job{Name: "gate", Package: "owner/lint"}
	artifact.Jobs = []*models.Job{step, gates}
	find := func(tool string, job *models.Job) *matcher.Finding {
		return &matcher.Finding{Category: "Linter", RuleID: "rule", Tool: tool, Location: "ci.yml", Artifact: artifact, Job: job}
	}
	runs := Runs([]*matcher.Finding{find("Ruff", step), find("ruff", step), find("Ruff", gates), find("", nil)}, nil)
	assert.Len(t, runs, 3)
	assert.Equal(t, Advisory, runs[0].Verdict)
	assert.Equal(t, Run{Category: "Linter", Tool: "Ruff", Verdict: Enforcing, Location: "ci.yml", Job: "gate", Command: "owner/lint"}, runs[1])
	assert.Equal(t, Run{Category: "Linter", Tool: "rule", Verdict: Enforcing, Location: "ci.yml", Command: "Lint"}, runs[2])
}

// A step's command is the part of it that runs the tool, whatever else the
// step or its rule covers. Of two rules, the stronger verdict counts.
func TestRunsIdentifyTheCommand(t *testing.T) {
	rule := &rules.Rule{ID: "tests", Regex: regexp.MustCompile(`\b(?:cargo test|pytest)\b`)}
	job := &models.Job{Name: "unit", Run: "npm ci\ncargo test   --locked\npytest -q || true"}
	artifact := &models.Artifact{Location: "ci.yml", Jobs: []*models.Job{job}, Triggers: []models.Trigger{{Event: "pull_request"}}}
	find := func(tool string, rule *rules.Rule) *matcher.Finding {
		return &matcher.Finding{Category: "Unit Tests", RuleID: "tests", Tool: tool, Location: "ci.yml", Artifact: artifact, Job: job, Rule: rule}
	}
	commands := func(findings ...*matcher.Finding) []string {
		var got []string
		for _, run := range Runs(findings, nil) {
			got = append(got, string(run.Verdict)+": "+run.Command)
		}
		return got
	}
	swallowed := &rules.Rule{ID: "tests", Regex: regexp.MustCompile(`\bpytest\b`)}
	assert.Equal(t, "cargo test --locked", Runs([]*matcher.Finding{find("cargo test", rule)}, nil)[0].Command)
	assert.Equal(t, []string{"advisory: pytest -q"}, commands(find("pytest", swallowed)))
	assert.Equal(t, []string{"enforcing: unit"}, commands(find("pytest", swallowed), find("pytest", nil)))
	assert.Equal(t, "cargo test --locked; pytest -q", Runs([]*matcher.Finding{find("Renamed", rule)}, nil)[0].Command)
}
