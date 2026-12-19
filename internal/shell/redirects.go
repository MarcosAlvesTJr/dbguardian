package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

func (w *walker) stdinRedirect(r *syntax.Redirect) (Stdin, bool) {
	if r.N != nil && r.N.Value != "0" {
		return Stdin{}, false
	}
	switch r.Op {
	case syntax.Hdoc, syntax.DashHdoc:
		body := w.heredocBody(r.Word, r.Hdoc)
		if r.Op == syntax.DashHdoc {
			body.Value = stripLeadingTabs(body.Value)
		}
		return Stdin{Kind: StdinHeredoc, Word: body}, true
	case syntax.WordHdoc:
		return Stdin{Kind: StdinHereString, Word: w.word(r.Word)}, true
	case syntax.RdrIn:
		return Stdin{Kind: StdinFile, Word: w.word(r.Word)}, true
	case syntax.RdrInOut, syntax.DplIn:
		return Stdin{Kind: StdinUnsupported}, true
	}
	return Stdin{}, false
}

// stripLeadingTabs removes the tabs that <<- removes from each line of a heredoc.
func stripLeadingTabs(body string) string {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimLeft(line, "\t")
	}
	return strings.Join(lines, "\n")
}
