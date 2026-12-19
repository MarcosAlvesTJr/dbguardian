// Package psql checks the SQL that a psql call would run, without a database.
package psql

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MarcosAlvesTJr/dbguardian/internal/shell"
)

// maxScriptSize bounds the files read, so a large file cannot stall the check.
const maxScriptSize = 1 << 20

// The options psql's getopt accepts. Anything not listed is rejected.
const (
	shortValueOptions = "cfdhpUFRPT"
	shortFlagOptions  = "XAtqeEabnxH1wW0z"
)

var (
	longValueOptions = []string{
		"command", "file", "dbname", "host", "port", "username",
		"field-separator", "record-separator", "pset", "table-attr",
	}
	longFlagOptions = []string{
		"no-psqlrc", "no-align", "tuples-only", "quiet", "echo-all", "echo-queries",
		"echo-errors", "expanded", "html", "csv", "single-transaction",
		"field-separator-zero", "record-separator-zero",
	}
)

type source struct {
	// flag is 'c' for -c or 'f' for -f.
	flag  byte
	value shell.Word
}

// Check returns nil when the psql call in inv runs only SQL that policy allows.
// cwd is the directory that relative file paths are resolved against.
func Check(inv shell.Invocation, cwd string) error {
	sources, err := parseArgs(inv.Args)
	if err != nil {
		return err
	}
	// Without -c or -f, psql reads its SQL from standard input.
	if len(sources) == 0 {
		sources = append(sources, source{flag: 'f', value: shell.Word{Value: "-", Literal: true}})
	}
	for _, src := range sources {
		label, script, err := scriptOf(src, inv, cwd)
		if err == nil {
			err = checkScript(script)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
	}
	return nil
}

func parseArgs(args []shell.Word) ([]source, error) {
	var sources []source
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case !arg.Literal:
			return nil, fmt.Errorf("psql argument %s is not literal", arg.Raw)
		case arg.Value == "--":
			for _, rest := range args[i+1:] {
				if !rest.Literal {
					return nil, fmt.Errorf("psql argument %s is not literal", rest.Raw)
				}
			}
			return sources, nil
		case strings.HasPrefix(arg.Value, "--"):
			name, inline, hasInline := strings.Cut(arg.Value[2:], "=")
			switch {
			case name == "set" || name == "variable":
				return nil, fmt.Errorf("psql --%s is not allowed: it substitutes variables into the SQL", name)
			case name == "single-step":
				return nil, errors.New("psql --single-step is interactive and not allowed")
			case name == "output" || name == "log-file":
				return nil, fmt.Errorf("psql --%s writes a file and is not allowed", name)
			case slices.Contains(longValueOptions, name):
				value, next, err := optionValue(args, i, "--"+name, inline, hasInline)
				if err != nil {
					return nil, err
				}
				i = next
				switch name {
				case "command":
					sources = append(sources, source{flag: 'c', value: value})
				case "file":
					sources = append(sources, source{flag: 'f', value: value})
				}
			case slices.Contains(longFlagOptions, name) && !hasInline:
			default:
				return nil, fmt.Errorf("unsupported psql option %s", arg.Value)
			}
		case strings.HasPrefix(arg.Value, "-") && len(arg.Value) > 1:
			letters := arg.Value[1:]
			for j := 0; j < len(letters); j++ {
				letter := letters[j]
				switch {
				case strings.IndexByte(shortValueOptions, letter) >= 0:
					// The value is the rest of the cluster (-cSELECT) or the next argument (-c SELECT).
					value := shell.Word{Value: letters[j+1:], Literal: true, Raw: letters[j+1:]}
					if j+1 == len(letters) {
						var err error
						value, i, err = optionValue(args, i, "-"+string(letter), "", false)
						if err != nil {
							return nil, err
						}
					}
					switch letter {
					case 'c':
						sources = append(sources, source{flag: 'c', value: value})
					case 'f':
						sources = append(sources, source{flag: 'f', value: value})
					}
					j = len(letters)
				case strings.IndexByte(shortFlagOptions, letter) >= 0:
				case letter == 's':
					return nil, errors.New("psql -s is interactive and not allowed")
				case letter == 'v':
					return nil, errors.New("psql -v is not allowed: it substitutes variables into the SQL")
				case letter == 'o' || letter == 'L':
					return nil, fmt.Errorf("psql -%c writes a file and is not allowed", letter)
				default:
					return nil, fmt.Errorf("unsupported psql option -%c", letter)
				}
			}
		}
		// Anything else is a positional argument, which psql uses only as a name.
	}
	return sources, nil
}

// optionValue returns the value of an option: the text after "=" for a long
// option written that way, or else the next argument. It returns the index of
// the last argument it used.
func optionValue(args []shell.Word, i int, option, inline string, hasInline bool) (shell.Word, int, error) {
	if hasInline {
		return shell.Word{Value: inline, Literal: true, Raw: inline}, i, nil
	}
	if i+1 >= len(args) {
		return shell.Word{}, i, fmt.Errorf("psql option %s needs a value", option)
	}
	return args[i+1], i + 1, nil
}

// scriptOf returns the label used in deny reasons and the SQL that one source runs.
func scriptOf(src source, inv shell.Invocation, cwd string) (string, string, error) {
	if src.flag == 'c' {
		if !src.value.Literal {
			return "psql -c", "", errors.New("SQL is not literal")
		}
		return "psql -c", src.value.Value, nil
	}
	if src.value.Literal && src.value.Value == "-" {
		script, err := stdinScript(inv.Stdin, cwd)
		return "psql stdin", script, err
	}
	label := "psql -f " + src.value.Raw
	if inv.Container {
		return label, "", errors.New("cannot read files inside a container")
	}
	if !src.value.Literal {
		return label, "", errors.New("file name is not literal")
	}
	script, err := readFile(src.value.Value, cwd)
	return label, script, err
}

func stdinScript(stdin shell.Stdin, cwd string) (string, error) {
	switch stdin.Kind {
	case shell.StdinNone:
		return "", errors.New("interactive psql is not allowed; pass the SQL with -c or a heredoc")
	case shell.StdinPipe:
		return "", errors.New("SQL comes from a pipe; pass it with -c or a heredoc")
	case shell.StdinUnsupported:
		return "", errors.New("unsupported stdin redirect; pass the SQL with -c or a heredoc")
	case shell.StdinShellScript:
		return "", errors.New("psql would read the rest of the shell script; pass the SQL with -c or a heredoc")
	case shell.StdinHeredoc, shell.StdinHereString:
		if !stdin.Word.Literal {
			return "", errors.New("SQL is not literal")
		}
		return stdin.Word.Value, nil
	case shell.StdinFile:
		// The shell reads a redirected file on the host, even when psql runs in a container.
		if !stdin.Word.Literal {
			return "", errors.New("file name is not literal")
		}
		return readFile(stdin.Word.Value, cwd)
	}
	return "", errors.New("unknown stdin source")
}

func readFile(name, cwd string) (string, error) {
	path := name
	if !filepath.IsAbs(path) && cwd != "" {
		path = filepath.Join(cwd, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("cannot read %s: not a regular file", name)
	}
	if info.Size() > maxScriptSize {
		return "", fmt.Errorf("cannot read %s: file is larger than %d bytes", name, maxScriptSize)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", name, err)
	}
	return string(data), nil
}
