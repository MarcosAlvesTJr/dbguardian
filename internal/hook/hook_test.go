package hook

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func bashInput(t *testing.T, command string) *strings.Reader {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"cwd":        t.TempDir(),
		"tool_name":  "Bash",
		"tool_input": map[string]any{"command": command},
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReader(string(data))
}

func TestCommitRule(t *testing.T) {
	cases := []struct {
		name    string
		command string
		verdict Verdict
		reason  string
	}{
		{"read", `dbguardian query "SELECT 1"`, Allow, ""},
		{"preview", `dbguardian query --db rw "DELETE FROM t WHERE id = 1"`, Allow, ""},
		{"commit", `dbguardian query --commit "DELETE FROM t WHERE id = 1"`, Ask, "applies a database write"},
		{"commit after db", `dbguardian query --db rw --commit "DELETE FROM t WHERE id = 1"`, Ask, "applies a database write"},
		{"commit with value", `dbguardian query --commit=true "DELETE FROM t WHERE id = 1"`, Ask, "applies a database write"},
		{"commit after the SQL", `dbguardian query "DELETE FROM t WHERE id = 1" --commit`, Ask, "applies a database write"},
		{"commit as SQL after --", `dbguardian query -- --commit`, Allow, ""},
		{"absolute path through rtk", `rtk /Users/me/go/bin/dbguardian query --commit "UPDATE t SET a = 1 WHERE id = 1"`, Ask, "applies a database write"},
		{"in bash -c", `bash -c 'dbguardian query --commit "UPDATE t SET a = 1 WHERE id = 1"'`, Ask, "applies a database write"},
		{"in a heredoc script", "bash <<'EOF'\ndbguardian query --commit 'DELETE FROM t WHERE id = 1'\nEOF", Ask, "applies a database write"},
		{"variable argument", `dbguardian query $FLAGS "DELETE FROM t WHERE id = 1"`, Ask, "not literal"},
		{"variable subcommand", `dbguardian $SUB --commit`, Ask, "not literal"},
		{"dynamic executable", `G=db; ${G}guardian query --commit "DELETE FROM t WHERE id = 1"`, Ask, "cannot rule out dbguardian query --commit"},
		{"unknown wrapper", `nohup dbguardian query --commit "DELETE FROM t WHERE id = 1"`, Ask, "nohup"},
		{"other subcommand", `dbguardian connection list`, Allow, ""},
		{"commit flag of another command", `git commit -m "dbguardian query --commit"`, Allow, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := commitRule(tc.command, "")
			if d.Verdict != tc.verdict || !strings.Contains(d.Reason, tc.reason) {
				t.Errorf("commitRule(%q) = %+v, want verdict %d with %q", tc.command, d, tc.verdict, tc.reason)
			}
		})
	}
}

func TestDecideTakesTheStrictestRule(t *testing.T) {
	cases := []struct {
		name    string
		command string
		verdict Verdict
	}{
		{"nothing to check", `ls -la`, Allow},
		{"ask only", `dbguardian query --commit "DELETE FROM t WHERE id = 1"`, Ask},
		{"deny wins over ask", `dbguardian query --commit "DELETE FROM t WHERE id = 1"; psql -c "DROP TABLE t"`, Deny},
		{"unresolved command is denied", `P=ps; ${P}ql -c "DROP TABLE t"`, Deny},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if d := Decide(bashInput(t, tc.command)); d.Verdict != tc.verdict {
				t.Errorf("Decide(%q) = %+v, want verdict %d", tc.command, d, tc.verdict)
			}
		})
	}
}

func TestWrite(t *testing.T) {
	cases := []struct {
		decision Decision
		want     string
	}{
		{Decision{}, ""},
		{ask("check it"), `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"dbguardian: check it"}}` + "\n"},
		{deny("no <way>"), `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"dbguardian: no <way>"}}` + "\n"},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		if err := tc.decision.Write(&out); err != nil {
			t.Fatal(err)
		}
		if out.String() != tc.want {
			t.Errorf("Write(%+v) = %q, want %q", tc.decision, out.String(), tc.want)
		}
	}
}
