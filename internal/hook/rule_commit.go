package hook

import (
	"errors"
	"strings"

	"github.com/MarcosAlvesTJr/dbguardian/internal/shell"
)

// commitRule asks the user before dbguardian query --commit applies a write.
// When it cannot tell whether a call commits, it asks too.
func commitRule(command, _ string) Decision {
	calls, err := shell.Find(command, "dbguardian")
	if err != nil {
		if errors.Is(err, shell.ErrUnresolvedExecution) {
			return ask("this command may apply a database write (" + err.Error() + ")")
		}
		return ask(err.Error() + ", so it may apply a database write")
	}
	for _, call := range calls {
		if reason := commitReason(call.Args); reason != "" {
			return ask(reason)
		}
	}
	return Decision{}
}

// Flags end at "--": after it, "--commit" is SQL.
func commitReason(args []shell.Word) string {
	if len(args) == 0 {
		return ""
	}
	if !args[0].Literal {
		return "the dbguardian subcommand is not literal, so it may apply a database write"
	}
	if args[0].Value != "query" {
		return ""
	}
	for _, a := range args[1:] {
		if !a.Literal {
			return "an argument of dbguardian query is not literal, so it may include --commit"
		}
		if a.Value == "--" {
			return ""
		}
		if a.Value == "--commit" || strings.HasPrefix(a.Value, "--commit=") {
			return "dbguardian query --commit applies a database write; check its preview summary before you allow it"
		}
	}
	return ""
}
