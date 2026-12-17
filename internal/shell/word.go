package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Word is a shell word. Value is what the program receives when Literal is true.
// Otherwise the value depends on expansions and is unknown. Raw is the source text.
type Word struct {
	Value   string
	Literal bool
	Raw     string
}

// textContext decides which characters are special in a piece of text.
type textContext int

const (
	// ctxWord is unquoted text in a word: any backslash escapes, and globs and braces apply.
	ctxWord textContext = iota
	ctxDouble
	// ctxHeredoc is the body of a heredoc with an unquoted delimiter.
	ctxHeredoc
	// ctxRaw is the body of a heredoc with a quoted delimiter: nothing is special.
	ctxRaw
)

func (w *walker) word(word *syntax.Word) Word {
	if word == nil {
		return Word{Literal: true}
	}
	var b strings.Builder
	literal := collectParts(word.Parts, ctxWord, true, &b)
	return Word{Value: b.String(), Literal: literal, Raw: w.raw(word)}
}

// A quoted delimiter turns off expansion, so the body is taken exactly as written.
func (w *walker) heredocBody(delim, body *syntax.Word) Word {
	if body == nil {
		return Word{Literal: true}
	}
	ctx := ctxHeredoc
	if quotedDelimiter(delim) {
		ctx = ctxRaw
	}
	var b strings.Builder
	literal := collectParts(body.Parts, ctx, false, &b)
	return Word{Value: b.String(), Literal: literal, Raw: w.raw(body)}
}

func quotedDelimiter(delim *syntax.Word) bool {
	if delim == nil {
		return false
	}
	for _, part := range delim.Parts {
		lit, ok := part.(*syntax.Lit)
		if !ok || strings.ContainsAny(lit.Value, `\'"`) {
			return true
		}
	}
	return false
}

// collectParts appends the value of parts to b and reports whether every part
// has a value known before the shell runs. Any parameter expansion, command
// substitution, arithmetic expansion or process substitution makes it non-literal.
func collectParts(parts []syntax.WordPart, ctx textContext, leading bool, b *strings.Builder) bool {
	literal := true
	for i, part := range parts {
		switch p := part.(type) {
		case *syntax.Lit:
			if !collectText(p.Value, ctx, leading && i == 0, b) {
				literal = false
			}
		case *syntax.SglQuoted:
			if p.Dollar {
				literal = false
				continue
			}
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			if p.Dollar || !collectParts(p.Parts, ctxDouble, false, b) {
				literal = false
			}
		default:
			literal = false
		}
	}
	return literal
}

func collectText(raw string, ctx textContext, leading bool, b *strings.Builder) bool {
	literal := true
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '\\' && ctx != ctxRaw && i+1 < len(raw) && escapes(ctx, raw[i+1]) {
			if next := raw[i+1]; next != '\n' {
				b.WriteByte(next)
			}
			i++
			continue
		}
		if ctx == ctxWord {
			if strings.IndexByte("*?[{}", c) >= 0 || (c == '~' && leading && i == 0) {
				literal = false
			}
		}
		b.WriteByte(c)
	}
	return literal
}

func escapes(ctx textContext, next byte) bool {
	switch ctx {
	case ctxWord:
		return true
	case ctxDouble:
		return strings.IndexByte("$`\"\\\n", next) >= 0
	case ctxHeredoc:
		return strings.IndexByte("$`\\\n", next) >= 0
	}
	return false
}
