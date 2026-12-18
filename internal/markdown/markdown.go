// Package markdown makes untrusted values safe to put in a Markdown report.
package markdown

import (
	"strings"

	"github.com/MustacheCase/zanadir/utils"
)

// Cell is Text that cannot end a table cell.
func Cell(text string) string {
	return strings.ReplaceAll(Text(text), "|", "\\|")
}

// A zero-width space after @ is how GitHub's own bots quote a name without notifying it.
var prose = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\\", "\\\\", "[", "\\[", "]", "\\]", "@", "@&#8203;")

// Text makes a value safe as Markdown prose on one line.
func Text(text string) string {
	return prose.Replace(oneLine(text))
}

func oneLine(text string) string {
	return utils.Printable(strings.Join(strings.Fields(text), " "))
}

// Code wraps a value in a code span its own backticks cannot close.
func Code(text string) string {
	text = oneLine(text)
	fence := "`"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	if strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") {
		text = " " + text + " "
	}
	return fence + text + fence
}
