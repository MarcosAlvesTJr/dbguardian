package psql

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/MarcosAlvesTJr/dbguardian/internal/policy"
)

var (
	onOffOptions = []string{"on", "off", "auto"}
	psetOptions  = []string{"format", "border", "tuples_only", "null", "expanded"}
)

// checkScript splits a psql script into SQL statements and meta-commands, the way
// psql reads them, and checks each statement with policy.Check. Semicolons,
// backslashes and comment markers inside quotes or comments have no effect.
func checkScript(script string) error {
	var (
		stmt  strings.Builder
		found bool
	)
	flush := func() error {
		sql := stmt.String()
		stmt.Reset()
		if strings.TrimSpace(sql) == "" {
			return nil
		}
		found = true
		return policy.Check(sql)
	}

	for i := 0; i < len(script); {
		c := script[i]
		switch {
		case c == ';':
			if err := flush(); err != nil {
				return err
			}
			i++
		case c == '\\':
			argsEnd, resume := metaEnd(script, i)
			endsStatement, err := checkMeta(script[i+1 : argsEnd])
			if err != nil {
				return err
			}
			found = true
			if endsStatement {
				if err := flush(); err != nil {
					return err
				}
			}
			i = resume
		case strings.HasPrefix(script[i:], "--"):
			// A line comment is replaced by a space so the words on either side stay apart.
			stmt.WriteByte(' ')
			i = lineCommentEnd(script, i)
		case strings.HasPrefix(script[i:], "/*"):
			stmt.WriteByte(' ')
			i = blockCommentEnd(script, i)
		case c == '\'':
			end := quotedEnd(script, i, '\'', false)
			stmt.WriteString(script[i:end])
			i = end
		case (c == 'E' || c == 'e') && i+1 < len(script) && script[i+1] == '\'' && !precededByName(script, i):
			end := quotedEnd(script, i+1, '\'', true)
			stmt.WriteString(script[i:end])
			i = end
		case c == '"':
			end := quotedEnd(script, i, '"', false)
			stmt.WriteString(script[i:end])
			i = end
		case c == '$' && !precededByName(script, i) && dollarTag(script, i) != "":
			tag := dollarTag(script, i)
			end := len(script)
			if close := strings.Index(script[i+len(tag):], tag); close >= 0 {
				end = i + len(tag) + close + len(tag)
			}
			stmt.WriteString(script[i:end])
			i = end
		default:
			stmt.WriteByte(c)
			i++
		}
	}

	if err := flush(); err != nil {
		return err
	}
	if !found {
		return errors.New("no SQL found")
	}
	return nil
}

// metaEnd returns where the meta-command that starts with the backslash at
// s[i] ends its arguments, and where lexing resumes. A meta-command runs to the
// end of the line, or to a \\ separator after which SQL continues.
func metaEnd(s string, i int) (int, int) {
	for j := i + 1; j < len(s); j++ {
		if s[j] == '\n' {
			return j, j
		}
		if strings.HasPrefix(s[j:], `\\`) {
			return j, j + 2
		}
	}
	return len(s), len(s)
}

// checkMeta allows the meta-commands that do not write files, run programs or
// change the connection. It reports whether the command ends the current statement.
func checkMeta(text string) (bool, error) {
	name, rawArgs := splitMeta(text)
	if strings.Contains(text, "`") {
		return false, fmt.Errorf("meta-command \\%s contains a backtick, which psql runs as a shell command", name)
	}
	args := strings.TrimSpace(rawArgs)
	fields := strings.Fields(args)

	switch name {
	case "g", "gx":
		if args != "" {
			return false, fmt.Errorf("meta-command \\%s with arguments is not allowed", name)
		}
		return true, nil
	case "x", "timing":
		if len(fields) > 1 || (len(fields) == 1 && !slices.Contains(onOffOptions, fields[0])) {
			return false, fmt.Errorf("meta-command \\%s %s is not allowed", name, args)
		}
		return false, nil
	case "pset":
		if len(fields) == 0 || !slices.Contains(psetOptions, fields[0]) {
			return false, fmt.Errorf("meta-command \\pset %s is not allowed", args)
		}
		return false, nil
	case "l", "list", "conninfo", "echo", "qecho", "q":
		return false, nil
	}
	// Every \d command (\d, \dt, \dt+, \df, ...) only describes objects.
	if strings.HasPrefix(name, "d") {
		return false, nil
	}
	return false, fmt.Errorf("meta-command \\%s is not allowed", name)
}

// splitMeta splits the text after a backslash into the command name and the arguments.
// A name is a run of letters and underscores (lo_import), or a single other
// character such as ! or ?.
func splitMeta(text string) (string, string) {
	if text == "" {
		return "", ""
	}
	if !isLetter(text[0]) {
		return text[:1], text[1:]
	}
	n := 0
	for n < len(text) && (isLetter(text[n]) || text[n] == '_') {
		n++
	}
	return text[:n], text[n:]
}

// lineCommentEnd returns the index of the newline that ends the comment at s[i].
func lineCommentEnd(s string, i int) int {
	if end := strings.IndexByte(s[i:], '\n'); end >= 0 {
		return i + end
	}
	return len(s)
}

// blockCommentEnd returns the index after the block comment at s[i]. Block
// comments nest in psql.
func blockCommentEnd(s string, i int) int {
	depth := 0
	for j := i; j < len(s); {
		switch {
		case strings.HasPrefix(s[j:], "/*"):
			depth++
			j += 2
		case strings.HasPrefix(s[j:], "*/"):
			depth--
			j += 2
			if depth == 0 {
				return j
			}
		default:
			j++
		}
	}
	return len(s)
}

// quotedEnd returns the index after the quoted text that opens at s[i]. A doubled
// quote is an escaped quote. In an E-string a backslash escapes the next character.
func quotedEnd(s string, i int, quote byte, backslashEscapes bool) int {
	for j := i + 1; j < len(s); j++ {
		switch {
		case backslashEscapes && s[j] == '\\':
			j++
		case s[j] == quote:
			if j+1 < len(s) && s[j+1] == quote {
				j++
				continue
			}
			return j + 1
		}
	}
	return len(s)
}

// dollarTag returns the opening tag of a dollar-quoted string at s[i], such as $$ or
// $body$, or an empty string when there is none. A tag cannot start with a digit,
// because $1 is a parameter.
func dollarTag(s string, i int) string {
	j := i + 1
	if j < len(s) && isDigit(s[j]) {
		return ""
	}
	for j < len(s) && isTagChar(s[j]) {
		j++
	}
	if j < len(s) && s[j] == '$' {
		return s[i : j+1]
	}
	return ""
}

// precededByName reports whether s[i] continues a name, such as the E in abcE'x'.
func precededByName(s string, i int) bool {
	return i > 0 && (isTagChar(s[i-1]) || s[i-1] == '$')
}

func isLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isTagChar(c byte) bool {
	return isLetter(c) || isDigit(c) || c == '_'
}
