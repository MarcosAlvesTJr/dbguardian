package cli

import (
	"fmt"
	"io"
	"strings"
)

func readSQL(args []string, stdin io.Reader) (string, error) {
	if len(args) == 1 {
		return args[0], nil
	}
	input, err := io.ReadAll(stdin)
	if err != nil {
		return "", fmt.Errorf("cannot read SQL from stdin: %w", err)
	}
	return string(input), nil
}

// protectLeadingComment inserts the "--" terminator before SQL that starts with
// a "--" comment, which would otherwise be parsed as a flag.
func protectLeadingComment(args []string) []string {
	result := make([]string, 0, len(args)+1)
	for i, arg := range args {
		if arg == "--" {
			return append(result, args[i:]...)
		}
		if isSQLComment(arg) {
			result = append(result, "--")
			return append(result, args[i:]...)
		}
		result = append(result, arg)
	}
	return result
}

// isSQLComment reports whether arg starts with "--" and has whitespace where a
// flag would have its name.
func isSQLComment(arg string) bool {
	if !strings.HasPrefix(arg, "--") {
		return false
	}
	end := strings.IndexAny(arg, " \t\r\n=")
	return end != -1 && arg[end] != '='
}
