package output

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/MustacheCase/zanadir/internal/sarif"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/MustacheCase/zanadir/config"
	"github.com/MustacheCase/zanadir/score"
	"github.com/MustacheCase/zanadir/suggester"
)

func getSampleSuggestions() []*suggester.CategorySuggestion {
	return []*suggester.CategorySuggestion{
		{
			Name:        "Secrets",
			Description: "Detect hardcoded secrets in source code repositories using specialized tools.",
			Suggestions: []*suggester.Suggestion{
				{Name: "Gitleaks"},
				{Name: "TruffleHog"},
			},
		},
		{
			Name:        "Licenses",
			Description: "Analyze open source license usage and compliance.",
			Suggestions: []*suggester.Suggestion{
				{Name: "FOSSA"},
			},
		},
	}
}

func captureStdout(f func()) string {
	var buf bytes.Buffer
	stdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	f()

	_ = w.Close()
	os.Stdout = stdout
	_, _ = io.Copy(&buf, r)
	return buf.String()
}

func TestResponse_JSONOutput(t *testing.T) {
	service := NewOutputService()
	suggestions := getSampleSuggestions()
	suggestions[0].ID = "Secrets Detection"
	suggestions[0].Suggestions[0].Repository = "https://github.com/gitleaks/gitleaks"
	suggestions[0].Suggestions[0].Language = "Go"

	out := captureStdout(func() {
		err := service.Response(Report{
			Suggestions:   suggestions,
			Format:        "json",
			Score:         score.Score{Covered: 8, Total: 11},
			Weakened:      []Weakness{{Category: "SCA", Verdict: "advisory", Location: ".github/workflows/nightly.yml"}, {Category: "Linter", Verdict: "partial"}},
			NotApplicable: []string{"IaC Security"},
			Platforms:     []string{"github", "gitlab"},
			Covered: []Coverage{
				{Category: "SCA", Verdict: "advisory", Tools: []Tool{{Name: "Grype", Verdict: "advisory", Locations: []string{".github/workflows/nightly.yml"}}}},
				{Category: "Linter", Verdict: "partial", Tools: []Tool{{Name: "Ruff", Verdict: "partial"}}},
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	want := map[string]any{
		"score":     map[string]any{"covered": 8.0, "total": 11.0},
		"platforms": []any{"github", "gitlab"},
		"uncovered": []any{
			map[string]any{
				"id": "Secrets Detection", "name": "Secrets",
				"description": "Detect hardcoded secrets in source code repositories using specialized tools.",
				"suggestions": []any{
					map[string]any{"name": "Gitleaks", "repository": "https://github.com/gitleaks/gitleaks", "description": "", "language": "Go"},
					map[string]any{"name": "TruffleHog", "repository": "", "description": ""},
				},
			},
			map[string]any{
				"id": "", "name": "Licenses", "description": "Analyze open source license usage and compliance.",
				"suggestions": []any{map[string]any{"name": "FOSSA", "repository": "", "description": ""}},
			},
		},
		"weakened": []any{
			map[string]any{"category": "SCA", "verdict": "advisory", "location": ".github/workflows/nightly.yml"},
			map[string]any{"category": "Linter", "verdict": "partial"},
		},
		"notApplicable": []any{"IaC Security"},
		"covered": []any{
			map[string]any{"category": "SCA", "verdict": "advisory", "tools": []any{
				map[string]any{"name": "Grype", "verdict": "advisory", "locations": []any{".github/workflows/nightly.yml"}},
			}},
			map[string]any{"category": "Linter", "verdict": "partial", "tools": []any{
				map[string]any{"name": "Ruff", "verdict": "partial", "locations": []any{}},
			}},
		},
	}
	if !reflect.DeepEqual(want, got) {
		t.Errorf("unexpected JSON:\n%s", out)
	}
}

// A fully covered repository used to print null; every list is an array.
func TestResponse_JSONOutputWithNothingToReport(t *testing.T) {
	out := captureStdout(func() {
		if err := NewOutputService().Response(Report{Format: "json", Score: score.Score{Covered: 11, Total: 11}}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
	for _, key := range []string{`"platforms": []`, `"uncovered": []`, `"weakened": []`, `"notApplicable": []`, `"covered": []`} {
		if !strings.Contains(out, key) {
			t.Errorf("expected %s in:\n%s", key, out)
		}
	}
	if strings.Contains(out, "null") {
		t.Errorf("no list should be null:\n%s", out)
	}
}

func TestResponse_TableOutput(t *testing.T) {
	service := NewOutputService()
	suggestions := getSampleSuggestions()

	out := captureStdout(func() {
		err := service.Response(Report{Suggestions: suggestions, Format: config.OutputTable})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	lowerOut := strings.ToLower(out)
	if !strings.Contains(lowerOut, "category") || !strings.Contains(lowerOut, "description") || !strings.Contains(lowerOut, "suggested tools") {
		t.Errorf("table header is missing or incorrect in output:\n%v", out)
	}
}

func TestResponse_SARIFOutput(t *testing.T) {
	service := NewOutputService()
	suggestions := getSampleSuggestions()

	out := captureStdout(func() {
		err := service.Response(Report{Suggestions: suggestions, Format: config.OutputSARIF})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	var report sarif.Log
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("output is not valid SARIF JSON: %v", err)
	}

	if report.Version != sarif.Version {
		t.Errorf("expected SARIF version %q, got %q", sarif.Version, report.Version)
	}
	if len(report.Runs) != 1 {
		t.Fatalf("expected 1 run, got %d", len(report.Runs))
	}
	if got := len(report.Runs[0].Results); got != len(suggestions) {
		t.Errorf("expected %d results, got %d", len(suggestions), got)
	}
}

func TestResponse_WritesSARIFToFile(t *testing.T) {
	service := NewOutputService()
	suggestions := getSampleSuggestions()
	path := filepath.Join(t.TempDir(), "zanadir.sarif")

	out := captureStdout(func() {
		if err := service.Response(Report{Suggestions: suggestions, Format: config.OutputSARIF, DestPath: path}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if strings.TrimSpace(out) != "" {
		t.Errorf("expected nothing on stdout when writing to a file, got:\n%s", out)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("report file not written: %v", err)
	}
	var report sarif.Log
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatalf("file is not valid SARIF: %v", err)
	}
	if len(report.Runs) != 1 || len(report.Runs[0].Results) != len(suggestions) {
		t.Errorf("expected 1 run with %d results, got %d runs", len(suggestions), len(report.Runs))
	}
}

func TestResponse_WritesTableToFile(t *testing.T) {
	service := NewOutputService()
	path := filepath.Join(t.TempDir(), "report.txt")

	if err := service.Response(Report{Suggestions: getSampleSuggestions(), Format: config.OutputTable, DestPath: path}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("report file not written: %v", err)
	}
	if !strings.Contains(strings.ToLower(string(data)), "suggested tools") {
		t.Errorf("table header missing from file:\n%s", data)
	}
}

func TestResponse_ReportsUnwritableDestination(t *testing.T) {
	service := NewOutputService()
	path := filepath.Join(t.TempDir(), "no-such-dir", "zanadir.sarif")

	err := service.Response(Report{Suggestions: getSampleSuggestions(), Format: config.OutputSARIF, DestPath: path})
	if err == nil {
		t.Fatal("expected an error for an unwritable destination")
	}
	if !strings.Contains(err.Error(), "failed to open output file") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestResponse_TableStatesWhenNothingToSuggest(t *testing.T) {
	service := NewOutputService()

	out := captureStdout(func() {
		if err := service.Response(Report{Suggestions: nil, Format: config.OutputTable, Score: score.Score{Covered: 11, Total: 11}}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(out, "all categories are covered") {
		t.Errorf("expected an explicit all-clear, got:\n%q", out)
	}
	if strings.Contains(out, "CATEGORY") || strings.Contains(out, "|---") {
		t.Errorf("expected no table when there is nothing to show, got:\n%s", out)
	}
}

func TestResponse_TableLeadsWithACount(t *testing.T) {
	service := NewOutputService()

	out := captureStdout(func() {
		report := Report{Suggestions: getSampleSuggestions(), Format: config.OutputTable, Score: score.Score{Covered: 9, Total: 11}}
		if err := service.Response(report); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.HasPrefix(out, "Coverage 9/11 - 2 categories need attention:") {
		t.Errorf("expected the score and count to lead the output, got:\n%s", out)
	}
	if !strings.Contains(strings.ToLower(out), "suggested tools") {
		t.Errorf("table should still render below the headline:\n%s", out)
	}
}

func TestHeadlineLeadsWithTheScoreWhenThereIsOne(t *testing.T) {
	for _, tc := range []struct {
		coverage score.Score
		count    int
		want     string
	}{
		{score.Score{Covered: 9, Total: 11}, 2, "Coverage 9/11 - 2 categories need attention:"},
		{score.Score{Covered: 10, Total: 11}, 1, "Coverage 10/11 - 1 category needs attention:"},
		{score.Score{Covered: 11, Total: 11}, 0, "Coverage 11/11 - all categories are covered."},
	} {
		if got := headline(tc.coverage, tc.count); got != tc.want {
			t.Errorf("headline(%v, %d) = %q, want %q", tc.coverage, tc.count, got, tc.want)
		}
	}
}

func TestHeadlineIsGrammatical(t *testing.T) {
	for count, want := range map[int]string{
		0: "No category is scored: each one is excluded or not applicable.",
		1: "1 category needs attention:",
		2: "2 categories need attention:",
	} {
		if got := headline(score.Score{}, count); got != want {
			t.Errorf("headline(%d) = %q, want %q", count, got, want)
		}
	}
}

func TestResponse_NoColourWhenNotATerminal(t *testing.T) {
	service := NewOutputService()
	path := filepath.Join(t.TempDir(), "report.txt")

	if err := service.Response(Report{Suggestions: getSampleSuggestions(), Format: config.OutputTable, DestPath: path}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("report not written: %v", err)
	}
	if bytes.Contains(data, []byte("\x1b[")) {
		t.Errorf("file report contains ANSI escapes:\n%q", data)
	}

	out := captureStdout(func() {
		_ = service.Response(Report{Suggestions: getSampleSuggestions(), Format: config.OutputTable})
	})
	if strings.Contains(out, "\x1b[") {
		t.Errorf("piped stdout contains ANSI escapes:\n%q", out)
	}
}

func TestResponse_MachineFormatsHaveNoHeadline(t *testing.T) {
	service := NewOutputService()

	for _, format := range []string{"json", config.OutputSARIF} {
		out := captureStdout(func() {
			if err := service.Response(Report{Suggestions: getSampleSuggestions(), Format: format}); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
		if !strings.HasPrefix(strings.TrimSpace(out), "[") && !strings.HasPrefix(strings.TrimSpace(out), "{") {
			t.Errorf("%s output should start with its own payload, got:\n%.80s", format, out)
		}
		if strings.Contains(out, "need attention") {
			t.Errorf("%s output must not contain the human headline", format)
		}
	}
}

type failingWriter struct{ err error }

func (f failingWriter) Write([]byte) (int, error) { return 0, f.err }

// failsAfter accepts its first n writes, so an error can land inside the table
// rather than on the headline above it.
type failsAfter struct {
	n   int
	err error
}

func (f *failsAfter) Write(p []byte) (int, error) {
	if f.n == 0 {
		return 0, f.err
	}
	f.n--
	return len(p), nil
}

func TestRenderPropagatesWriteErrorInsideTheTable(t *testing.T) {
	boom := errors.New("disk full")
	err := render(&failsAfter{n: 1, err: boom}, Report{Suggestions: getSampleSuggestions(), Format: config.OutputTable})
	if !errors.Is(err, boom) {
		t.Errorf("expected the table's write error to propagate, got %v", err)
	}
}

func TestUseColour(t *testing.T) {
	t.Run("not a file", func(t *testing.T) {
		if useColour(&bytes.Buffer{}) {
			t.Error("a plain writer is not a terminal")
		}
	})

	t.Run("regular file", func(t *testing.T) {
		f, err := os.Create(filepath.Join(t.TempDir(), "out.txt"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()

		if useColour(f) {
			t.Error("a regular file is not a terminal")
		}
	})

	t.Run("NO_COLOR wins over everything", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		if useColour(os.Stdout) {
			t.Error("NO_COLOR must suppress colour even on a terminal")
		}
	})
}

func TestPaint(t *testing.T) {
	if got := paint(false, ansiBold, "plain"); got != "plain" {
		t.Errorf("disabled paint should not wrap: %q", got)
	}
	if got := paint(true, ansiBold, "loud"); got != ansiBold+"loud"+ansiReset {
		t.Errorf("enabled paint should wrap in the style: %q", got)
	}
}

func TestRenderPropagatesWriteErrors(t *testing.T) {
	boom := errors.New("disk full")
	w := failingWriter{err: boom}

	for _, format := range []string{config.OutputTable, config.OutputSARIF, "json"} {
		t.Run(format, func(t *testing.T) {
			err := render(w, Report{Suggestions: getSampleSuggestions(), Format: format})
			if !errors.Is(err, boom) {
				t.Errorf("expected the write error to propagate, got %v", err)
			}
		})
	}
}

func TestRenderPropagatesWriteErrorOnAllClear(t *testing.T) {
	boom := errors.New("disk full")

	if err := render(failingWriter{err: boom}, Report{Format: config.OutputTable}); !errors.Is(err, boom) {
		t.Errorf("expected the write error to propagate, got %v", err)
	}
}

func TestResponse_ReportIsReadableByOthers(t *testing.T) {
	service := NewOutputService()
	path := filepath.Join(t.TempDir(), "zanadir.sarif")

	if err := service.Response(Report{Suggestions: getSampleSuggestions(), Format: config.OutputSARIF, DestPath: path}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("report not written: %v", err)
	}
	if perm := info.Mode().Perm(); perm&0o044 == 0 {
		t.Errorf("report mode %#o is owner-only; another user cannot read it "+
			"(if this fails locally, check for a restrictive umask)", perm)
	}
}

func TestResponse_MarkdownOutput(t *testing.T) {
	service := NewOutputService()

	suggestions := []*suggester.CategorySuggestion{
		{
			Name:        "Secrets",
			Description: "Detect hardcoded secrets.",
			Suggestions: []*suggester.Suggestion{
				{Name: "Gitleaks", Repository: "https://github.com/gitleaks/gitleaks"},
				{Name: "In-house scanner"},
			},
		},
		{Name: "Licenses", Description: "Analyze licence usage.", Suggestions: []*suggester.Suggestion{{Name: "FOSSA", Repository: "https://github.com/fossas/fossa-cli"}}},
	}

	out := captureStdout(func() {
		report := Report{Suggestions: suggestions, Format: config.OutputMarkdown, Score: score.Score{Covered: 9, Total: 11}}
		if err := service.Response(report); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.HasPrefix(out, MarkdownMarker) {
		t.Errorf("the marker must lead so a workflow can find its own comment, got:\n%s", out)
	}
	if !strings.Contains(out, "Coverage 9/11 - 2 categories need attention:") {
		t.Errorf("headline missing:\n%s", out)
	}
	if !strings.Contains(out, "| Category | Description | Suggested tools |") {
		t.Errorf("table header missing:\n%s", out)
	}
	if !strings.Contains(out, "[Gitleaks](https://github.com/gitleaks/gitleaks)") {
		t.Errorf("tools should link to their repository:\n%s", out)
	}
	if !strings.Contains(out, "In-house scanner") || strings.Contains(out, "[In-house scanner](") {
		t.Errorf("a tool with no repository should render as plain text:\n%s", out)
	}
	if got := strings.Count(out, "\n|"); got != 4 {
		t.Errorf("expected a header, a separator and 2 rows, got %d table lines:\n%s", got, out)
	}
}

func TestResponse_MarkdownOmitsTheTableWhenCovered(t *testing.T) {
	service := NewOutputService()

	out := captureStdout(func() {
		report := Report{Suggestions: nil, Format: config.OutputMarkdown, Score: score.Score{Covered: 11, Total: 11}}
		if err := service.Response(report); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(out, "Coverage 11/11 - all categories are covered.") {
		t.Errorf("expected the all-clear, got:\n%s", out)
	}
	if strings.Contains(out, "| Category |") {
		t.Errorf("expected no table when there is nothing to show, got:\n%s", out)
	}
	if !strings.HasSuffix(out, MarkdownFooter) {
		t.Errorf("expected the comment to end with the link back to zanadir, got:\n%s", out)
	}
}

func sampleWeaknesses() []Weakness {
	return []Weakness{
		{Category: "Linter", Verdict: "partial", Location: ".github/workflows/push.yml"},
		{Category: "Secrets Detection", Verdict: "advisory", Location: ".github/workflows/ci.yml", Repair: "remove `continue-on-error: true` from the step"},
	}
}

// A control that is present but cannot fail the build leads the report, with
// its fix, above the table of missing categories.
func TestResponse_TableListsWeakenedControls(t *testing.T) {
	service := NewOutputService()

	out := captureStdout(func() {
		report := Report{
			Suggestions: getSampleSuggestions(),
			Format:      config.OutputTable,
			Score:       score.Score{Covered: 9, Total: 11},
			Weakened:    sampleWeaknesses(),
		}
		if err := service.Response(report); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(out, "2 covered categories are weakened:") {
		t.Errorf("weakened headline missing:\n%s", out)
	}
	if !strings.HasPrefix(out, "Coverage 9/11 - 4 categories need attention:\n\n2 covered categories are weakened:\n") {
		t.Errorf("the weakened block should follow the headline, which counts it:\n%s", out)
	}
	if !strings.Contains(out, "  Secrets Detection is advisory (.github/workflows/ci.yml)\n    Fix: remove `continue-on-error: true` from the step.\n") {
		t.Errorf("weakness detail and fix missing:\n%s", out)
	}
	if !strings.Contains(out, "  Linter is partial (.github/workflows/push.yml)\n  Secrets") {
		t.Errorf("a weakness without a repair has no fix line:\n%s", out)
	}
	if !strings.Contains(out, "\n2 categories are not covered:\n\n|") {
		t.Errorf("the table needs its own headline after the weakened block:\n%s", out)
	}
	if strings.Index(out, "SUGGESTED TOOLS") < strings.Index(out, "are weakened") {
		t.Error("the weakened block should come before the table")
	}
}

// Nothing missing is not the same as nothing wrong, so the all-clear still has
// to carry the weakened controls.
func TestResponse_TableListsWeaknessesWithNothingMissing(t *testing.T) {
	service := NewOutputService()

	out := captureStdout(func() {
		report := Report{
			Format:   config.OutputTable,
			Score:    score.Score{Covered: 11, Total: 11},
			Weakened: sampleWeaknesses()[:1],
		}
		if err := service.Response(report); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.HasPrefix(out, "Coverage 11/11 - 1 category needs attention:\n\n1 covered category is weakened:\n") {
		t.Errorf("a weakened control is not an all-clear:\n%s", out)
	}
	if strings.Contains(out, "not covered") || strings.Contains(out, "|---") {
		t.Errorf("expected no table with nothing missing:\n%s", out)
	}
}

func TestMissingHeadlineIsGrammatical(t *testing.T) {
	for count, want := range map[int]string{1: "1 category is not covered:", 3: "3 categories are not covered:"} {
		if got := missingHeadline(count); got != want {
			t.Errorf("missingHeadline(%d) = %q, want %q", count, got, want)
		}
	}
}

func TestResponse_TableOmitsTheWeakenedBlockWhenThereIsNone(t *testing.T) {
	service := NewOutputService()

	out := captureStdout(func() {
		if err := service.Response(Report{Suggestions: getSampleSuggestions(), Format: config.OutputTable}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if strings.Contains(out, "weakened") {
		t.Errorf("expected no weakened block:\n%s", out)
	}
}

func TestResponse_MarkdownListsWeakenedControls(t *testing.T) {
	service := NewOutputService()

	out := captureStdout(func() {
		report := Report{Format: config.OutputMarkdown, Score: score.Score{Covered: 11, Total: 11}, Weakened: sampleWeaknesses()}
		if err := service.Response(report); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(out, "**2 covered categories are weakened:**") {
		t.Errorf("weakened headline missing:\n%s", out)
	}
	if !strings.Contains(out, "- `Linter` is **partial** in `.github/workflows/push.yml`\n- `Secrets") {
		t.Errorf("weakness detail missing:\n%s", out)
	}
	if !strings.Contains(out, "- `Secrets Detection` is **advisory** in `.github/workflows/ci.yml`\n  - Fix: remove `continue-on-error: true` from the step.\n") {
		t.Errorf("fix missing:\n%s", out)
	}
	if !strings.Contains(out, "Coverage 11/11 - 2 categories need attention:") {
		t.Errorf("the headline should count the weakened controls:\n%s", out)
	}
}

func TestResponse_MarkdownLeadsWithWeakenedControls(t *testing.T) {
	out := captureStdout(func() {
		report := Report{Suggestions: getSampleSuggestions(), Format: config.OutputMarkdown, Score: score.Score{Covered: 9, Total: 11},
			Weakened: sampleWeaknesses(), NotApplicable: []string{"IaC Security"}, Gate: &Gate{Branch: "main"}}
		if err := NewOutputService().Response(report); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	order := []string{"4 categories need attention:", "**2 covered categories are weakened:**", "**2 categories are not covered:**", "| Category |", "Merge settings for main", "not applicable"}
	last := -1
	for _, part := range order {
		at := strings.Index(out, part)
		if at <= last {
			t.Fatalf("%q is missing or out of order:\n%s", part, out)
		}
		last = at
	}
}

// Code scanning's default setup has no file to name.
func TestResponse_WeaknessWithoutALocation(t *testing.T) {
	service := NewOutputService()
	weakened := []Weakness{{Category: "SAST", Verdict: "partial", Reason: "CodeQL analyses only python"}}
	for format, want := range map[string]string{
		config.OutputTable:    "  SAST is partial: CodeQL analyses only python\n",
		config.OutputMarkdown: "- `SAST` is **partial**: CodeQL analyses only python\n",
	} {
		out := captureStdout(func() {
			if err := service.Response(Report{Format: format, Score: score.Score{Covered: 11, Total: 11}, Weakened: weakened}); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
		if !strings.Contains(out, want) {
			t.Errorf("%s: want %q in:\n%s", format, want, out)
		}
	}
}

// failAfterWriter succeeds for a number of writes and then fails, so an error
// partway through a multi-line block can be reached.
type failAfterWriter struct {
	ok  int
	err error
}

func (f *failAfterWriter) Write(p []byte) (int, error) {
	if f.ok > 0 {
		f.ok--
		return len(p), nil
	}
	return 0, f.err
}

func TestRenderWeakenedPropagatesWriteErrors(t *testing.T) {
	boom := errors.New("disk full")
	weaknesses := sampleWeaknesses()

	t.Run("on the headline", func(t *testing.T) {
		if err := renderWeakened(failingWriter{err: boom}, weaknesses, false); !errors.Is(err, boom) {
			t.Errorf("expected the write error to propagate, got %v", err)
		}
	})

	t.Run("part way through the list", func(t *testing.T) {
		// The headline and the first weakness land, the second does not.
		w := &failAfterWriter{ok: 2, err: boom}
		if err := renderWeakened(w, weaknesses, false); !errors.Is(err, boom) {
			t.Errorf("expected the write error to propagate, got %v", err)
		}
	})

	t.Run("on a fix", func(t *testing.T) {
		w := &failAfterWriter{ok: 3, err: boom}
		if err := renderWeakened(w, weaknesses, false); !errors.Is(err, boom) {
			t.Errorf("expected the write error to propagate, got %v", err)
		}
	})

	t.Run("nothing to write cannot fail", func(t *testing.T) {
		if err := renderWeakened(failingWriter{err: boom}, nil, false); err != nil {
			t.Errorf("an empty block should not touch the writer, got %v", err)
		}
	})
}

// The weakened block is written after the table and after the all-clear, so
// both callers have to propagate a failure from it.
func TestRenderPropagatesWeakenedWriteError(t *testing.T) {
	boom := errors.New("disk full")

	t.Run("after the all-clear", func(t *testing.T) {
		w := &failAfterWriter{ok: 1, err: boom}
		err := render(w, Report{Format: config.OutputTable, Weakened: sampleWeaknesses()})
		if !errors.Is(err, boom) {
			t.Errorf("expected the write error to propagate, got %v", err)
		}
	})
}

// The score's denominator shrinks when a category is ruled out, so the report
// has to say which, or the number looks arbitrary.
func TestResponse_TableNamesCategoriesThatAreNotApplicable(t *testing.T) {
	service := NewOutputService()

	out := captureStdout(func() {
		report := Report{
			Suggestions:   getSampleSuggestions(),
			Format:        config.OutputTable,
			Score:         score.Score{Covered: 8, Total: 10},
			NotApplicable: []string{"IaC Security"},
		}
		if err := service.Response(report); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(out, "IaC Security is not applicable and is out of the score") {
		t.Errorf("expected the ruled-out category to be named:\n%s", out)
	}
}

func TestNotApplicableLine(t *testing.T) {
	one := notApplicableLine([]string{"IaC Security"})
	if !strings.HasPrefix(one, "IaC Security is not applicable") {
		t.Errorf("singular form reads badly: %q", one)
	}

	two := notApplicableLine([]string{"IaC Security", "Performance Testing"})
	if !strings.Contains(two, "2 categories are not applicable") || !strings.Contains(two, "IaC Security, Performance Testing") {
		t.Errorf("plural form reads badly: %q", two)
	}
}

func TestResponse_MarkdownNamesCategoriesThatAreNotApplicable(t *testing.T) {
	service := NewOutputService()

	out := captureStdout(func() {
		report := Report{Format: config.OutputMarkdown, Score: score.Score{Covered: 10, Total: 10}, NotApplicable: []string{"IaC Security"}}
		if err := service.Response(report); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	if !strings.Contains(out, "_IaC Security is not applicable") {
		t.Errorf("expected the ruled-out category in markdown:\n%s", out)
	}
}

func TestRenderNotApplicablePropagatesWriteErrors(t *testing.T) {
	boom := errors.New("disk full")

	if err := renderNotApplicable(failingWriter{err: boom}, []string{"IaC Security"}, false); !errors.Is(err, boom) {
		t.Errorf("expected the write error to propagate, got %v", err)
	}
	if err := renderNotApplicable(failingWriter{err: boom}, nil, false); err != nil {
		t.Errorf("an empty line should not touch the writer, got %v", err)
	}
}

// failOnWriter fails once it sees a given string, so the failing write is the
// one intended rather than whichever happens to land Nth.
type failOnWriter struct {
	substr string
	err    error
}

func (f failOnWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), f.substr) {
		return 0, f.err
	}
	return len(p), nil
}

// The weakened and not-applicable blocks are written after the table, so a
// failure in either has to come back out through render.
func TestRenderPropagatesErrorsFromTheBlocksBelowTheTable(t *testing.T) {
	boom := errors.New("disk full")
	report := Report{
		Suggestions:   getSampleSuggestions(),
		Format:        config.OutputTable,
		Weakened:      sampleWeaknesses(),
		NotApplicable: []string{"IaC Security"},
	}

	t.Run("weakened", func(t *testing.T) {
		err := render(failOnWriter{substr: "are weakened", err: boom}, report)
		if !errors.Is(err, boom) {
			t.Errorf("expected the write error to propagate, got %v", err)
		}
	})

	t.Run("the table's headline", func(t *testing.T) {
		err := render(failOnWriter{substr: "not covered", err: boom}, report)
		if !errors.Is(err, boom) {
			t.Errorf("expected the write error to propagate, got %v", err)
		}
	})

	t.Run("not applicable", func(t *testing.T) {
		err := render(failOnWriter{substr: "not applicable", err: boom}, report)
		if !errors.Is(err, boom) {
			t.Errorf("expected the write error to propagate, got %v", err)
		}
	})
}

func gatedReport(format string) Report {
	return Report{
		Format:   format,
		Score:    score.Score{Covered: 11, Total: 11},
		Weakened: []Weakness{{Category: "SAST", Verdict: "partial", Location: ".github/workflows/codeql.yml", Reason: "its check is not required to merge"}},
		Gate: &Gate{Branch: "main", Scanning: []string{"zizmor"},
			Problems: []string{`ruleset "checks" requires "Run tests" but applies to no branch`}},
	}
}

func TestResponse_ReportsSCAEcosystemGap(t *testing.T) {
	const reason = "govulncheck checks only Go; Python dependencies detected from repository manifests have no enforcing SCA check"
	for _, format := range []string{config.OutputTable, config.OutputMarkdown, config.OutputJSON} {
		t.Run(format, func(t *testing.T) {
			out, err := renderString(Report{
				Format:   format,
				Weakened: []Weakness{{Category: "SCA", Verdict: "partial", Reason: reason}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, reason) {
				t.Errorf("ecosystem gap reason missing:\n%s", out)
			}
			if format == config.OutputJSON {
				var report struct {
					Weakened []Weakness `json:"weakened"`
				}
				if err := json.Unmarshal([]byte(out), &report); err != nil {
					t.Fatal(err)
				}
				if len(report.Weakened) != 1 || report.Weakened[0].Verdict != "partial" || report.Weakened[0].Reason != reason {
					t.Errorf("unexpected weakened controls: %+v", report.Weakened)
				}
			}
		})
	}
}

func TestResponse_ReportsTheMergeSettings(t *testing.T) {
	markdown := gatedReport(config.OutputMarkdown)
	markdown.Gate.Required = []string{"Unit tests", "lint"}
	for _, tt := range []struct {
		report Report
		want   []string
	}{
		{gatedReport(config.OutputTable), []string{
			"SAST is partial (.github/workflows/codeql.yml): its check is not required to merge",
			"Merge settings for main:\n  No check is required to merge into main.\n  Code scanning alerts block a merge from: zizmor.\n  Problem: ruleset \"checks\" requires \"Run tests\" but applies to no branch.",
		}},
		{markdown, []string{
			"- `SAST` is **partial** in `.github/workflows/codeql.yml`: its check is not required to merge",
			"**Merge settings for main:**\n\n- Required to merge: Unit tests, lint.\n- Code scanning alerts block a merge from: zizmor.\n- Problem: ruleset",
		}},
		{gatedReport(config.OutputJSON), []string{
			`"reason": "its check is not required to merge"`,
			"\"requiredChecks\": {\n    \"branch\": \"main\",\n    \"required\": [],\n    \"codeScanning\": [\n      \"zizmor\"\n    ],",
		}},
		{gatedReport(config.OutputSARIF), []string{
			"SAST tooling is present but partial: its check is not required to merge, so a failing run does not block a pull request.",
		}},
	} {
		out, err := renderString(tt.report)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", tt.report.Format, err)
		}
		for _, want := range tt.want {
			if !strings.Contains(out, want) {
				t.Errorf("%s output lacks %q:\n%s", tt.report.Format, want, out)
			}
		}
	}

	out, _ := renderString(Report{Format: config.OutputJSON})
	if strings.Contains(out, "requiredChecks") {
		t.Error("requiredChecks is absent unless --required-checks read them")
	}
}

func TestRenderGatePropagatesWriteErrors(t *testing.T) {
	boom := errors.New("disk full")
	merge := &Gate{Branch: "main"}
	for name, err := range map[string]error{
		"title":           renderGate(failingWriter{err: boom}, merge, false),
		"line":            renderGate(&failAfterWriter{ok: 1, err: boom}, merge, false),
		"from the footer": render(&failAfterWriter{ok: 3, err: boom}, gatedReport(config.OutputTable)),
	} {
		if !errors.Is(err, boom) {
			t.Errorf("%s: expected the write error to propagate, got %v", name, err)
		}
	}
	if err := renderGate(failingWriter{err: boom}, nil, false); err != nil {
		t.Errorf("no gate should not touch the writer, got %v", err)
	}
}

func renderString(report Report) (string, error) {
	var b strings.Builder
	err := render(&b, report)
	return b.String(), err
}

func TestResponseWritesToTheGivenWriter(t *testing.T) {
	var b strings.Builder
	dest := filepath.Join(t.TempDir(), "unused.json")
	if err := NewOutputService().Response(Report{Format: "json", DestPath: dest, Writer: &b, Score: score.Score{Covered: 1, Total: 2}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `"covered": 1`) {
		t.Errorf("report not written to the writer: %s", b.String())
	}
	if _, err := os.Stat(dest); err == nil {
		t.Error("the writer wins over the destination")
	}
}

func TestRenderWeakenedEscapesControlCharacters(t *testing.T) {
	var b bytes.Buffer
	if err := renderWeakened(&b, []Weakness{{Category: "SCA", Verdict: "advisory", Location: "a\x1b[2Jb.yml"}}, false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "\x1b") || !strings.Contains(b.String(), `a\u001b[2Jb.yml`) {
		t.Errorf("the location is not escaped: %q", b.String())
	}
}

func sampleCovered() []Coverage {
	return []Coverage{
		{Category: "SCA", Verdict: "enforcing", Tools: []Tool{{Name: "nancy", Verdict: "enforcing"}, {Name: "Dependabot", Verdict: "enforcing"}}},
		{Category: "Secrets Detection", Verdict: "advisory", Tools: []Tool{{Name: "Gitleaks", Verdict: "advisory"}}},
	}
}

// Covered categories come last, aligned, with the verdict of any tool that
// cannot block a merge.
func TestResponse_TableListsCoveredCategories(t *testing.T) {
	var b bytes.Buffer
	if err := render(&b, Report{Format: config.OutputTable, Score: score.Score{Covered: 2, Total: 2}, Covered: sampleCovered()}); err != nil {
		t.Fatal(err)
	}
	want := "Coverage 2/2 - all categories are covered.\n\n2 categories are covered by:\n" +
		"  SCA                nancy, Dependabot\n" +
		"  Secrets Detection  Gitleaks (advisory)\n"
	if b.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", b.String(), want)
	}
}

func TestResponse_MarkdownListsCoveredCategories(t *testing.T) {
	var b bytes.Buffer
	covered := append(sampleCovered(), Coverage{Category: "Linter", Verdict: "enforcing", Tools: []Tool{{Name: "a|b", Verdict: "enforcing"}}})
	if err := render(&b, Report{Format: config.OutputMarkdown, Score: score.Score{Covered: 3, Total: 3}, Covered: covered}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<details><summary>3 categories are covered by:</summary>\n\n| Category | Tools |\n| --- | --- |\n",
		"| SCA | nancy, Dependabot |\n",
		"| Secrets Detection | Gitleaks (advisory) |\n",
		`| Linter | a\|b |`,
		"\n</details>\n",
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("expected %q in:\n%s", want, b.String())
		}
	}
}

// A name taken from what a rule matched comes from the repository.
func TestRenderCoveredEscapesControlCharacters(t *testing.T) {
	var b bytes.Buffer
	if err := renderCovered(&b, []Coverage{{Category: "SAST", Tools: []Tool{{Name: "acme\x1b[2J", Verdict: "enforcing"}}}}, false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "\x1b") || !strings.Contains(b.String(), `acme\u001b[2J`) {
		t.Errorf("the name is not escaped: %q", b.String())
	}
	if want := "1 category is covered by:"; !strings.Contains(b.String(), want) {
		t.Errorf("expected %q in %q", want, b.String())
	}
}

func TestRenderCoveredPropagatesWriteErrors(t *testing.T) {
	boom := errors.New("disk full")
	for _, substr := range []string{"covered by", "nancy"} {
		report := Report{Format: config.OutputTable, Score: score.Score{Covered: 2, Total: 2}, Covered: sampleCovered()}
		if err := render(failOnWriter{substr: substr, err: boom}, report); !errors.Is(err, boom) {
			t.Errorf("writing %q: expected the write error to propagate, got %v", substr, err)
		}
	}
	report := Report{Format: config.OutputTable, Score: score.Score{Covered: 2, Total: 2}, NotApplicable: []string{"IaC Security"}, Covered: sampleCovered()}
	if err := render(failOnWriter{substr: "not applicable", err: boom}, report); !errors.Is(err, boom) {
		t.Errorf("expected the not-applicable write error to propagate, got %v", err)
	}
}
