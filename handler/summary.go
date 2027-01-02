package handler

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/MustacheCase/zanadir/config"
	"github.com/MustacheCase/zanadir/output"
)

const starLine = "\n---\nFound this useful? [Star zanadir on GitHub](https://github.com/MustacheCase/zanadir) so more people find it.\n"

// addStepSummary adds the report, in markdown, to the GitHub Actions job
// summary. A summary that cannot be written never fails the scan.
func (h *Handler) addStepSummary(cfg *config.Config, report output.Report) {
	if cfg.StepSummary == "" || filepath.Clean(cfg.StepSummary) == filepath.Clean(cfg.OutputFile) {
		return
	}
	f, err := os.OpenFile(cfg.StepSummary, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "Warning: could not write the job summary: %v\n", err)
		return
	}
	defer func() { _ = f.Close() }()
	report.Format, report.DestPath, report.Writer = config.OutputMarkdown, "", f
	if err = h.OutputService.Response(report); err == nil {
		_, err = fmt.Fprint(f, starLine)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "Warning: could not write the job summary: %v\n", err)
	}
}
