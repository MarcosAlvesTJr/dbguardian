// Package hook decides whether Claude Code may run a Bash command, for the
// PreToolUse hook.
package hook

import (
	"encoding/json"
	"io"
)

// Verdict is what Claude Code does with the command. A higher value is stricter.
type Verdict int

const (
	Allow Verdict = iota
	// Ask makes Claude Code ask the user before it runs the command.
	Ask
	Deny
)

// Decision is a verdict and the reason shown to the user and to Claude.
type Decision struct {
	Verdict Verdict
	Reason  string
}

func ask(reason string) Decision  { return Decision{Verdict: Ask, Reason: "dbguardian: " + reason} }
func deny(reason string) Decision { return Decision{Verdict: Deny, Reason: "dbguardian: " + reason} }

// stricter returns the decision that wins when two rules disagree.
func stricter(a, b Decision) Decision {
	if b.Verdict > a.Verdict {
		return b
	}
	return a
}

type output struct {
	HookSpecificOutput struct {
		HookEventName            string `json:"hookEventName"`
		PermissionDecision       string `json:"permissionDecision"`
		PermissionDecisionReason string `json:"permissionDecisionReason"`
	} `json:"hookSpecificOutput"`
}

// Write prints the decision in the form Claude Code reads. An allowed command
// prints nothing, which leaves the decision to Claude Code's own permissions.
func (d Decision) Write(w io.Writer) error {
	if d.Verdict == Allow {
		return nil
	}
	var out output
	out.HookSpecificOutput.HookEventName = "PreToolUse"
	out.HookSpecificOutput.PermissionDecision = map[Verdict]string{Ask: "ask", Deny: "deny"}[d.Verdict]
	out.HookSpecificOutput.PermissionDecisionReason = d.Reason
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}
