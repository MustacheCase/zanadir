package handler

import (
	"cmp"
	"slices"
	"strings"

	"github.com/MustacheCase/zanadir/grading"
	"github.com/MustacheCase/zanadir/output"
	"github.com/MustacheCase/zanadir/utils"
)

// runs grades each step, with locations two checkouts can share.
func (r *scanResult) runs() []grading.Run {
	runs := grading.Runs(r.findings, r.merge)
	for i := range runs {
		runs[i].Tool = utils.Printable(runs[i].Tool)
		runs[i].Location = utils.Printable(repoRelative(r.dir, runs[i].Location))
	}
	return runs
}

func runsOf(runs []grading.Run, category, tool string) []grading.Run {
	var of []grading.Run
	for _, run := range runs {
		if run.Category == category && strings.EqualFold(run.Tool, tool) {
			of = append(of, run)
		}
	}
	return of
}

// describeSteps fills in a regression from the steps that got worse: the
// weakest verdict, and a repair when they all need the same one.
func describeSteps(regression *output.Regression, weakened []grading.Run) {
	var locations []string
	now, repair := weakened[0].Verdict, weakened[0].Repair
	for _, run := range weakened {
		if grading.Worse(run.Verdict, now) {
			now = run.Verdict
		}
		if run.Repair != repair {
			repair = ""
		}
		if run.Location != "" && !slices.Contains(locations, run.Location) {
			locations = append(locations, run.Location)
		}
		if step := utils.Printable(cmp.Or(run.Command, run.Job)); !slices.Contains(regression.Steps, step) {
			regression.Steps = append(regression.Steps, step)
		}
	}
	regression.Now, regression.Location, regression.Repair = string(now), strings.Join(locations, " and "), utils.Printable(repair)
}
