package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/MustacheCase/zanadir/config"
	"github.com/MustacheCase/zanadir/internal/markdown"
	"github.com/MustacheCase/zanadir/utils"
)

// NotCovered is the verdict of a category a change left with no tool.
const NotCovered = "not covered"

// ToolRemoved is the verdict of a tool a change took out of a category that
// still has others.
const ToolRemoved = "removed"

// Regression is a category a change left less protected than its base.
type Regression struct {
	Category string
	// Tool is set when only this tool got worse, not the category's verdict.
	Tool           string
	Was, Now       string
	Location       string
	Reason, Repair string
	// Steps are the commands that got worse while the tool still enforces in
	// another step.
	Steps []string
	// Removed are the base's tools the change took away.
	Removed []string
}

// Comparison is what a change made worse than its base, and nothing else.
type Comparison struct {
	Base        string
	Regressions []Regression
}

// CompareMarker lets a workflow find the comment it posted last time.
const CompareMarker = "<!-- zanadir-compare -->"

func renderComparison(w io.Writer, format string, c Comparison) error {
	switch format {
	case config.OutputMarkdown:
		return comparisonMarkdown(w, c)
	case config.OutputTable:
		return comparisonText(w, c)
	default:
		return comparisonJSON(w, c)
	}
}

// detail says what the regression is and, when one change undoes it, that change.
func (r Regression) detail() string {
	if r.Now == NotCovered {
		if len(r.Removed) == 0 {
			return ""
		}
		return joinNames(r.Removed) + " removed"
	}
	var parts []string
	for _, part := range []string{r.Reason, r.Repair} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "; ")
}

// maxSteps and maxStep keep a changed trigger, which weakens every step of a
// workflow, to one line.
const (
	maxSteps = 3
	maxStep  = 80
)

func stepList(steps []string, quote func(string) string) string {
	if len(steps) == 0 {
		return ""
	}
	shown := make([]string, 0, maxSteps+1)
	for _, step := range steps[:min(len(steps), maxSteps)] {
		shown = append(shown, quote(utils.Truncate(step, maxStep)))
	}
	if more := len(steps) - maxSteps; more > 0 {
		shown = append(shown, fmt.Sprintf("%d more", more))
	}
	return " in " + joinNames(shown)
}

func joinNames(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func comparisonText(w io.Writer, c Comparison) error {
	base := utils.Printable(c.Base)
	if len(c.Regressions) == 0 {
		_, err := fmt.Fprintf(w, "No CI regressions against %s.\n", base)
		return err
	}
	noun := "regressions"
	if len(c.Regressions) == 1 {
		noun = "regression"
	}
	if _, err := fmt.Fprintf(w, "%d CI %s against %s:\n", len(c.Regressions), noun, base); err != nil {
		return err
	}
	for _, r := range c.Regressions {
		subject := r.Category
		if r.Tool != "" {
			subject += ": " + r.Tool + stepList(r.Steps, func(step string) string { return `"` + step + `"` })
		}
		line := fmt.Sprintf("%s was %s, now %s", subject, r.Was, r.Now)
		if r.Location != "" {
			line += " (" + r.Location + ")"
		}
		if detail := r.detail(); detail != "" {
			line += ": " + detail
		}
		if _, err := fmt.Fprintf(w, "  %s.\n", utils.Printable(line)); err != nil {
			return err
		}
	}
	return nil
}

func comparisonMarkdown(w io.Writer, c Comparison) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n### zanadir\n\n", CompareMarker)
	if len(c.Regressions) == 0 {
		fmt.Fprintf(&b, "No CI regressions against %s.\n", markdown.Code(c.Base))
	} else {
		fmt.Fprintf(&b, "This change weakens CI against %s:\n\n", markdown.Code(c.Base))
	}
	for _, r := range c.Regressions {
		subject := markdown.Code(r.Category)
		if r.Tool != "" {
			subject += ": " + markdown.Code(r.Tool) + stepList(r.Steps, markdown.Code)
		}
		fmt.Fprintf(&b, "- %s was %s, now **%s**", subject, markdown.Text(r.Was), markdown.Text(r.Now))
		if r.Location != "" {
			fmt.Fprintf(&b, " in %s", markdown.Code(r.Location))
		}
		if detail := r.detail(); detail != "" {
			fmt.Fprintf(&b, ": %s", markdown.Text(detail))
		}
		b.WriteString("\n")
	}
	b.WriteString(MarkdownFooter)
	_, err := io.WriteString(w, b.String())
	return err
}

type jsonRegression struct {
	Category string   `json:"category"`
	Tool     string   `json:"tool,omitempty"`
	Was      string   `json:"was"`
	Now      string   `json:"now"`
	Location string   `json:"location,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Repair   string   `json:"repair,omitempty"`
	Steps    []string `json:"steps,omitempty"`
	Removed  []string `json:"removed,omitempty"`
}

func comparisonJSON(w io.Writer, c Comparison) error {
	out := struct {
		Base        string           `json:"base"`
		Regressions []jsonRegression `json:"regressions"`
	}{Base: c.Base, Regressions: []jsonRegression{}}
	for _, r := range c.Regressions {
		out.Regressions = append(out.Regressions, jsonRegression(r))
	}
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(out)
}
