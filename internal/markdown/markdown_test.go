package markdown

import "testing"

// A pipe ends a cell and a newline ends a row, so either one in a description
// silently breaks the rest of the table.
func TestMarkdownCellCannotBreakTheTable(t *testing.T) {
	for input, want := range map[string]string{
		"a | b":            `a \| b`,
		"line one\nline 2": "line one line 2",
		"  spaced   out  ": "spaced out",
		"plain":            "plain",
	} {
		if got := Cell(input); got != want {
			t.Errorf("Cell(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestMarkdownTextAndCode(t *testing.T) {
	for got, want := range map[string]string{
		Text("a <img src=x>\n & b|c"): "a &lt;img src=x&gt; &amp; b|c",
		Code("ci.yml"):                "`ci.yml`",
		Code("a`<b>`.yml"):            "``a`<b>`.yml``",
		Code("`x`"):                   "`` `x` ``",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// Text from a repository cannot become a link, an image, a mention or a
// terminal escape when a PR comment or job summary renders it.
func TestMarkdownNeutralisesLinksMentionsAndControls(t *testing.T) {
	for got, want := range map[string]string{
		Text("see [x](https://e.example) ![i](https://e.example/i.png)"): `see \[x\](https://e.example) !\[i\](https://e.example/i.png)`,
		Text("@octocat and @org/team"):                                   "@&#8203;octocat and @&#8203;org/team",
		Text(`a\[b`):                                                     `a\\\[b`,
		Text("x\x1b[2Jy\u009b"):                                          `x\\u001b\[2Jy\\u009b`,
		Cell("[a](b) | @c"):                                              `\[a\](b) \| @&#8203;c`,
		Code("a\x1bb"):                                                   "`a\\u001bb`",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
