package hook

import (
	"fmt"
	"io"
)

// rule decides about one Bash command; cwd is the directory it runs in.
type rule func(command, cwd string) Decision

var rules = []rule{psqlRule, commitRule}

// Decide reads Claude Code's hook input and decides about its Bash command.
// Every failure denies, including a panic, so a broken input never lets a
// command through.
func Decide(stdin io.Reader) (d Decision) {
	defer func() {
		if r := recover(); r != nil {
			d = deny(fmt.Sprintf("internal error: %v", r))
		}
	}()

	data, err := io.ReadAll(stdin)
	if err != nil {
		return deny("cannot read hook input: " + err.Error())
	}
	in, err := parseInput(data)
	if err != nil {
		return deny("invalid hook input: " + err.Error())
	}
	if in.ToolName != "Bash" {
		return Decision{}
	}
	if in.ToolInput == nil || in.ToolInput.Command == nil {
		return deny("hook input has no Bash command")
	}
	var decision Decision
	for _, r := range rules {
		decision = stricter(decision, r(*in.ToolInput.Command, in.Cwd))
	}
	return decision
}
