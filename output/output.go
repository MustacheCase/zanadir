// Package output renders a scan report as a table, JSON, SARIF or Markdown.
package output

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/MustacheCase/zanadir/config"
	"github.com/MustacheCase/zanadir/internal/markdown"
	"github.com/MustacheCase/zanadir/internal/repofs"
	"github.com/MustacheCase/zanadir/score"
	"github.com/MustacheCase/zanadir/suggester"
	"github.com/MustacheCase/zanadir/utils"
	"github.com/olekukonko/tablewriter"
	"github.com/olekukonko/tablewriter/renderer"
	"github.com/olekukonko/tablewriter/tw"
)

// Report is one scan result to render.
type Report struct {
	Suggestions []*suggester.CategorySuggestion
	Format      string
	DestPath    string // empty means stdout
	// Writer receives the report instead of DestPath when set.
	Writer io.Writer
	Anchor string // repo-relative path SARIF results point at
	// Score is the coverage summary. A zero total means every category was
	// excluded or ruled out, and the headline says so.
	Score score.Score
	// Weakened lists categories that have tooling which cannot fully protect
	// the repository. Informational: it never fails a scan.
	Weakened []Weakness
	// NotApplicable lists categories the repository has nothing for. They are
	// out of the score, so the report has to say which.
	NotApplicable []string
	// Platforms are the CI systems whose configuration was found.
	Platforms []string
	// Gate is what a merge into the default branch waits for; nil unless
	// --required-checks read it.
	Gate *Gate
	// Covered lists the categories that have tooling, and which.
	Covered []Coverage
	// Compare, when set, is the whole report: what a change made worse.
	Compare *Comparison
}

// Coverage is a covered category, its verdict and the tools behind it.
type Coverage struct {
	Category string
	Verdict  string
	Tools    []Tool
}

// Tool is a tool found in CI, its verdict and the files it runs in.
type Tool struct {
	Name      string
	Verdict   string
	Locations []string
}

// toolList names a category's tools, with the verdict of any that cannot
// block a merge.
func toolList(tools []Tool, name func(string) string) string {
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		label := name(tool.Name)
		if tool.Verdict != "enforcing" {
			label += " (" + tool.Verdict + ")"
		}
		names = append(names, label)
	}
	return strings.Join(names, ", ")
}

// Gate is the default branch's required checks and anything wrong with them.
type Gate struct {
	Branch   string
	Required []string
	// Scanning names the code scanning tools whose alerts block a merge.
	Scanning []string
	Problems []string
}

// Weakness is a category whose tooling is present but cannot fully protect the
// repository, with the workflow the verdict came from.
type Weakness struct {
	Category string
	Verdict  string
	Location string
	// Reason explains a verdict the workflow alone does not show.
	Reason string
	// Repair is the smallest change that makes the control enforcing.
	Repair string
	// AddTool says the repair is a tool that runs in the pipeline.
	AddTool bool
}

// because is a weakness's reason as a clause, or nothing.
func (w Weakness) because() string {
	if w.Reason == "" {
		return ""
	}
	return ": " + w.Reason
}

// gateLines describe what a merge into the default branch waits for.
func gateLines(g *Gate) (string, []string) {
	title := fmt.Sprintf("Merge settings for %s:", g.Branch)
	lines := []string{fmt.Sprintf("No check is required to merge into %s.", g.Branch)}
	if len(g.Required) > 0 {
		lines = []string{fmt.Sprintf("Required to merge: %s.", strings.Join(g.Required, ", "))}
	}
	if len(g.Scanning) > 0 {
		lines = append(lines, fmt.Sprintf("Code scanning alerts block a merge from: %s.", strings.Join(g.Scanning, ", ")))
	}
	for _, problem := range g.Problems {
		lines = append(lines, "Problem: "+problem+".")
	}
	return title, lines
}

// weakenedHeadline introduces the weakened block.
func weakenedHeadline(count int) string {
	if count == 1 {
		return "1 covered category is weakened:"
	}
	return fmt.Sprintf("%d covered categories are weakened:", count)
}

// missingHeadline introduces the table when weakened controls come before it.
func missingHeadline(count int) string {
	if count == 1 {
		return "1 category is not covered:"
	}
	return fmt.Sprintf("%d categories are not covered:", count)
}

// Output writes a Report in the format it asks for.
type Output interface {
	Response(report Report) error
}

type service struct{}

// Only the lines around the table are styled: tablewriter measures width in
// runes and escape codes would misalign every column.
const (
	ansiReset = "\x1b[0m"
	ansiBold  = "\x1b[1m"
	ansiGreen = "\x1b[32m"
)

func useColour(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func paint(enabled bool, style, text string) string {
	if !enabled {
		return text
	}
	return style + text + ansiReset
}

// headline summarises the scan, led by the coverage score when there is one.
func headline(s score.Score, count int) string {
	prefix := ""
	if s.Total > 0 {
		prefix = fmt.Sprintf("Coverage %s - ", s)
	}

	switch {
	// Only excluding or ruling out every category leaves nothing to score.
	case count == 0 && prefix == "":
		return "No category is scored: each one is excluded or not applicable."
	case count == 0:
		return prefix + "all categories are covered."
	case count == 1:
		return prefix + "1 category needs attention:"
	default:
		return prefix + fmt.Sprintf("%d categories need attention:", count)
	}
}

// MarkdownMarker lets a workflow find the comment it posted last time and
// update it, instead of adding one on every push.
const MarkdownMarker = "<!-- zanadir-report -->"

// MarkdownFooter ends a report posted as a comment, so the reviewers who read
// it can tell where it comes from.
const MarkdownFooter = "\n<sub>Reported by [zanadir](https://github.com/MustacheCase/zanadir), the open-source CI/CD security check · [Add it to your CI](https://github.com/MustacheCase/zanadir#installation)</sub>\n"

func renderMarkdown(w io.Writer, suggestions []*suggester.CategorySuggestion, coverage score.Score, weaknesses []Weakness, notApplicable []string, merge *Gate, covered []Coverage) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n### zanadir\n\n%s\n", MarkdownMarker, headline(coverage, len(suggestions)+len(weaknesses)))

	if len(weaknesses) > 0 {
		fmt.Fprintf(&b, "\n**%s**\n\n", weakenedHeadline(len(weaknesses)))
		for _, weakness := range weaknesses {
			where := ""
			if weakness.Location != "" {
				where = " in " + markdown.Code(weakness.Location)
			}
			fmt.Fprintf(&b, "- %s is **%s**%s%s\n",
				markdown.Code(weakness.Category), markdown.Text(weakness.Verdict), where, markdown.Text(weakness.because()))
			if weakness.Repair != "" {
				fmt.Fprintf(&b, "  - Fix: %s.\n", markdown.Text(weakness.Repair))
			}
		}
	}

	if len(suggestions) > 0 {
		if len(weaknesses) > 0 {
			fmt.Fprintf(&b, "\n**%s**\n", missingHeadline(len(suggestions)))
		}
		b.WriteString("\n| Category | Description | Suggested tools |\n| --- | --- | --- |\n")
		for _, suggestion := range suggestions {
			tools := make([]string, 0, len(suggestion.Suggestions))
			for _, tool := range suggestion.Suggestions {
				if tool.Repository == "" {
					tools = append(tools, markdown.Cell(tool.Name))
					continue
				}
				tools = append(tools, fmt.Sprintf("[%s](%s)", markdown.Cell(tool.Name), tool.Repository))
			}
			fmt.Fprintf(&b, "| %s | %s | %s |\n",
				markdown.Cell(suggestion.Name), markdown.Cell(suggestion.Description), strings.Join(tools, ", "))
		}
	}

	if merge != nil {
		title, lines := gateLines(merge)
		fmt.Fprintf(&b, "\n**%s**\n\n", markdown.Text(title))
		for _, line := range lines {
			fmt.Fprintf(&b, "- %s\n", markdown.Text(line))
		}
	}

	if len(notApplicable) > 0 {
		fmt.Fprintf(&b, "\n_%s_\n", markdown.Text(notApplicableLine(notApplicable)))
	}

	if len(covered) > 0 {
		fmt.Fprintf(&b, "\n<details><summary>%s</summary>\n\n| Category | Tools |\n| --- | --- |\n", coveredHeadline(len(covered)))
		for _, c := range covered {
			fmt.Fprintf(&b, "| %s | %s |\n", markdown.Cell(c.Category), toolList(c.Tools, markdown.Cell))
		}
		b.WriteString("\n</details>\n")
	}
	b.WriteString(MarkdownFooter)

	_, err := fmt.Fprint(w, b.String())
	return err
}

func notApplicableLine(categories []string) string {
	if len(categories) == 1 {
		return fmt.Sprintf("%s is not applicable and is out of the score: nothing in this repository needs it.", categories[0])
	}
	return fmt.Sprintf("%d categories are not applicable and are out of the score: %s.",
		len(categories), strings.Join(categories, ", "))
}

func renderNotApplicable(w io.Writer, categories []string, colour bool) error {
	if len(categories) == 0 {
		return nil
	}
	_, err := fmt.Fprintf(w, "\n%s\n", paint(colour, ansiGreen, notApplicableLine(categories)))
	return err
}

// coveredHeadline introduces the covered block.
func coveredHeadline(count int) string {
	if count == 1 {
		return "1 category is covered by:"
	}
	return fmt.Sprintf("%d categories are covered by:", count)
}

// renderCovered lists each covered category's tools, after everything that
// needs attention.
func renderCovered(w io.Writer, covered []Coverage, colour bool) error {
	if len(covered) == 0 {
		return nil
	}
	width := 0
	for _, c := range covered {
		width = max(width, len(c.Category))
	}
	if _, err := fmt.Fprintf(w, "\n%s\n", paint(colour, ansiBold, coveredHeadline(len(covered)))); err != nil {
		return err
	}
	for _, c := range covered {
		if _, err := fmt.Fprintf(w, "  %-*s  %s\n", width, c.Category, toolList(c.Tools, utils.Printable)); err != nil {
			return err
		}
	}
	return nil
}

// renderWeakened lists controls that are present but cannot fully protect the
// repository, each with its fix. It leads the report: a scanner everybody
// believes in is the finding a long table of missing categories would bury.
func renderWeakened(w io.Writer, weaknesses []Weakness, colour bool) error {
	if len(weaknesses) == 0 {
		return nil
	}

	if _, err := fmt.Fprintf(w, "%s\n", paint(colour, ansiBold, weakenedHeadline(len(weaknesses)))); err != nil {
		return err
	}
	for _, weakness := range weaknesses {
		where := ""
		if weakness.Location != "" {
			where = " (" + utils.Printable(weakness.Location) + ")"
		}
		if _, err := fmt.Fprintf(w, "  %s is %s%s%s\n", weakness.Category, weakness.Verdict, where, utils.Printable(weakness.because())); err != nil {
			return err
		}
		if weakness.Repair == "" {
			continue
		}
		if _, err := fmt.Fprintf(w, "    Fix: %s.\n", utils.Printable(weakness.Repair)); err != nil {
			return err
		}
	}
	return nil
}

func renderGate(w io.Writer, merge *Gate, colour bool) error {
	if merge == nil {
		return nil
	}
	title, lines := gateLines(merge)
	if _, err := fmt.Fprintf(w, "\n%s\n", paint(colour, ansiBold, utils.Printable(title))); err != nil {
		return err
	}
	for _, line := range lines {
		if _, err := fmt.Fprintf(w, "  %s\n", utils.Printable(line)); err != nil {
			return err
		}
	}
	return nil
}

// The returned close function is always safe to call.
func destination(path string) (io.Writer, func(), error) {
	if path == "" {
		return os.Stdout, func() {}, nil
	}
	// 0644: the action runs as root and the next step, as another user, must
	// read the report. It lists absent tooling, not secrets.
	f, err := repofs.CreateOutput(path, 0o644)
	if err != nil {
		return nil, func() {}, fmt.Errorf("failed to open output file %s: %w", path, err)
	}
	return f, func() { _ = f.Close() }, nil
}

func (s *service) Response(report Report) error {
	if report.Writer != nil {
		return render(report.Writer, report)
	}
	w, closeDest, err := destination(report.DestPath)
	if err != nil {
		return err
	}
	defer closeDest()

	return render(w, report)
}

func render(w io.Writer, report Report) error {
	if report.Compare != nil {
		return renderComparison(w, report.Format, *report.Compare)
	}
	switch report.Format {
	case config.OutputSARIF:
		return renderSarif(w, report.Suggestions, report.Anchor, report.Weakened)
	case config.OutputMarkdown:
		return renderMarkdown(w, report.Suggestions, report.Score, report.Weakened, report.NotApplicable, report.Gate, report.Covered)
	case config.OutputTable:
		return renderTable(w, report)
	default:
		return renderJSON(w, report)
	}
}

func renderTable(w io.Writer, report Report) error {
	suggestions := report.Suggestions
	colour := useColour(w)

	attention := len(suggestions) + len(report.Weakened)
	if attention == 0 {
		if _, err := fmt.Fprintln(w, paint(colour, ansiGreen, headline(report.Score, 0))); err != nil {
			return err
		}
		return renderFooter(w, report, colour)
	}

	if _, err := fmt.Fprintf(w, "%s\n\n", paint(colour, ansiBold, headline(report.Score, attention))); err != nil {
		return err
	}
	if err := renderWeakened(w, report.Weakened, colour); err != nil {
		return err
	}
	if len(suggestions) == 0 {
		return renderFooter(w, report, colour)
	}
	if len(report.Weakened) > 0 {
		if _, err := fmt.Fprintf(w, "\n%s\n\n", paint(colour, ansiBold, missingHeadline(len(suggestions)))); err != nil {
			return err
		}
	}

	rows := make([][]string, 0, len(suggestions))
	for _, suggestion := range suggestions {
		toolNames := []string{}
		for _, tool := range suggestion.Suggestions {
			toolNames = append(toolNames, tool.Name)
		}
		rows = append(rows, []string{suggestion.Name, suggestion.Description, strings.Join(toolNames, ", ")})
	}

	// tablewriter drops write errors, so the table is built in memory and
	// written in one call whose error is checked.
	var buf bytes.Buffer
	table := newTable(&buf)
	table.Header("Category", "Description", "Suggested Tools")
	err := table.Bulk(rows)
	if err == nil {
		err = table.Render()
	}
	if err == nil {
		_, err = w.Write(buf.Bytes())
	}
	if err != nil {
		return err
	}
	return renderFooter(w, report, colour)
}

// renderFooter writes what follows the table: the merge settings controls were
// judged against, and the categories left out.
func renderFooter(w io.Writer, report Report, colour bool) error {
	if err := renderGate(w, report.Gate, colour); err != nil {
		return err
	}
	if err := renderNotApplicable(w, report.NotApplicable, colour); err != nil {
		return err
	}
	return renderCovered(w, report.Covered, colour)
}

// NewOutputService returns the default Output.
func NewOutputService() Output {
	return &service{}
}

// newTable draws the ASCII grid tablewriter v0 drew, so upgrading the library
// does not change what a terminal or a log file shows.
func newTable(w io.Writer) *tablewriter.Table {
	symbols := tw.NewSymbolCustom("zanadir").WithRow("-").WithColumn("|").WithCenter("|").
		WithTopLeft("|").WithTopMid("|").WithTopRight("|").
		WithMidLeft("|").WithMidRight("|").
		WithBottomLeft("|").WithBottomMid("|").WithBottomRight("|").
		WithHeaderLeft("|").WithHeaderMid("|").WithHeaderRight("|")

	return tablewriter.NewTable(w,
		tablewriter.WithRenderer(renderer.NewBlueprint(tw.Rendition{
			Symbols:  symbols,
			Settings: tw.Settings{Separators: tw.Separators{BetweenRows: tw.On}},
		})),
		tablewriter.WithRowAutoWrap(tw.WrapNormal),
		tablewriter.WithRowMaxWidth(32),
		tablewriter.WithHeaderMaxWidth(32),
	)
}
