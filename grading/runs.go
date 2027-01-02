package grading

import (
	"cmp"
	"slices"
	"strings"

	"github.com/MustacheCase/zanadir/matcher"
	"github.com/MustacheCase/zanadir/models"
)

// Run is one step that runs a tool, graded on its own.
type Run struct {
	Category, Tool   string
	Verdict          Verdict
	Location, Repair string
	// Job is the job the step belongs to.
	Job string
	// Command is the commands that run the tool, else the step's action or name.
	Command string
}

// Runs grades every step that runs a tool, where ByCategory keeps only the
// strongest. A step that several rules match is one run.
func Runs(findings []*matcher.Finding, merge *Merge) []Run {
	type step struct {
		category, tool string
		artifact       *models.Artifact
		job            *models.Job
	}
	var runs []Run
	index := make(map[step]int)
	eachControl(findings, merge, func(finding *matcher.Finding, a Assessment) {
		run := Run{Category: finding.Category, Tool: cmp.Or(finding.Tool, finding.RuleID),
			Verdict: a.Verdict, Location: finding.Location, Repair: a.Repair}
		run.Job, run.Command = identify(finding)
		key := step{run.Category, strings.ToLower(run.Tool), finding.Artifact, finding.Job}
		if i, seen := index[key]; !seen {
			index[key] = len(runs)
			runs = append(runs, run)
		} else if stronger(run.Verdict, runs[i].Verdict) {
			runs[i] = run
		}
	})
	return runs
}

func identify(finding *matcher.Finding) (job, command string) {
	if finding.Job == nil {
		return "", finding.Artifact.Name
	}
	rule := finding.Rule
	if rule != nil && rule.Regex != nil {
		commands := matcher.Commands(matcher.RuleRun(finding.Job, rule), rule)
		// A rule can cover several tools that one step runs.
		own := slices.DeleteFunc(slices.Clone(commands), func(c string) bool { return rule.Tool(c) != finding.Tool })
		if len(own) == 0 {
			own = commands
		}
		command = strings.Join(strings.Fields(strings.Join(own, "; ")), " ")
	}
	return cmp.Or(finding.Job.Check, finding.Job.Name), cmp.Or(command, finding.Job.Package, finding.Job.Name)
}

// WeakenedRuns returns the steps of one tool that were enforcing in was and
// are weaker in now. A step that moved, or an advisory one added beside it, is
// not weakened: there are never more than the enforcing runs the tool lost,
// and each shares a lost run's command, or its job in the same file.
func WeakenedRuns(was, now []Run) []Run {
	enforcing := func(r Run) bool { return r.Verdict == Enforcing }
	weak := func(r Run) bool { return Weakened(r.Verdict) }
	dropped := len(filter(was, enforcing)) - len(filter(now, enforcing))
	lost := without(filter(was, enforcing), filter(now, enforcing))
	weaker := without(filter(now, weak), filter(was, weak))

	var found []Run
	for _, same := range []func(a, b Run) bool{
		sameStep,
		sameCommand,
		func(a, b Run) bool { return a.Job == b.Job && a.Location == b.Location },
	} {
		lost = slices.DeleteFunc(lost, func(before Run) bool {
			i := slices.IndexFunc(weaker, func(r Run) bool { return same(before, r) })
			if i < 0 || len(found) >= dropped {
				return false
			}
			found = append(found, weaker[i])
			weaker = slices.Delete(weaker, i, i+1)
			return true
		})
	}
	return found
}

func sameCommand(a, b Run) bool { return a.Command == b.Command }

func sameStep(a, b Run) bool { return sameCommand(a, b) && a.Location == b.Location }

func filter(runs []Run, keep func(Run) bool) []Run {
	return slices.DeleteFunc(slices.Clone(runs), func(r Run) bool { return !keep(r) })
}

// without takes each of other's commands off runs once, one in the same file
// if there is one.
func without(runs, other []Run) []Run {
	for _, same := range []func(a, b Run) bool{sameStep, sameCommand} {
		other = slices.DeleteFunc(slices.Clone(other), func(o Run) bool {
			i := slices.IndexFunc(runs, func(r Run) bool { return same(r, o) })
			if i >= 0 {
				runs = slices.Delete(runs, i, i+1)
			}
			return i >= 0
		})
	}
	return runs
}
