package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"dbguardian/internal/psql"
	"dbguardian/internal/shell"
)

type hookInput struct {
	Cwd       string `json:"cwd"`
	ToolName  string `json:"tool_name"`
	ToolInput *struct {
		Command *string `json:"command"`
	} `json:"tool_input"`
}

type hookOutput struct {
	HookSpecificOutput hookDecision `json:"hookSpecificOutput"`
}

type hookDecision struct {
	HookEventName            string `json:"hookEventName"`
	PermissionDecision       string `json:"permissionDecision"`
	PermissionDecisionReason string `json:"permissionDecisionReason"`
}

// Claude Code runs the command when the hook exits with an error, so a denial
// is reported on stdout with exit code 0.
func newHookCommand() *cobra.Command {
	return &cobra.Command{
		Use:                "hook",
		Short:              "Claude Code PreToolUse hook: deny Bash commands that run psql with unsafe SQL",
		Args:               cobra.ArbitraryArgs,
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			reason := hookReason(cmd.InOrStdin())
			if reason == "" {
				return nil
			}
			return writeDeny(cmd.OutOrStdout(), reason)
		},
	}
}

// hookReason returns why the Bash command in the hook input must be denied, or
// "" when it may run. Every failure denies, including a panic.
func hookReason(stdin io.Reader) (reason string) {
	defer func() {
		if r := recover(); r != nil {
			reason = fmt.Sprintf("dbguardian: internal error: %v", r)
		}
	}()

	data, err := io.ReadAll(stdin)
	if err != nil {
		return "dbguardian: cannot read hook input: " + err.Error()
	}
	var input *hookInput
	if err := json.Unmarshal(data, &input); err != nil {
		return "dbguardian: invalid hook input: " + err.Error()
	}
	if input == nil {
		return "dbguardian: invalid hook input: not a JSON object"
	}
	if input.ToolName != "Bash" {
		return ""
	}
	if input.ToolInput == nil || input.ToolInput.Command == nil {
		return "dbguardian: hook input has no Bash command"
	}
	if err := checkCommand(*input.ToolInput.Command, input.Cwd); err != nil {
		return "dbguardian: " + err.Error()
	}
	return ""
}

func checkCommand(command, cwd string) error {
	calls, err := shell.Find(command)
	if err != nil {
		return err
	}
	for _, call := range calls {
		if err := psql.Check(call, cwd); err != nil {
			return err
		}
	}
	return nil
}

func writeDeny(w io.Writer, reason string) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(hookOutput{HookSpecificOutput: hookDecision{
		HookEventName:            "PreToolUse",
		PermissionDecision:       "deny",
		PermissionDecisionReason: reason,
	}})
}
