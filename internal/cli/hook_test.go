package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type panickingReader struct{}

func (panickingReader) Read([]byte) (int, error) { panic("boom") }

func hookJSON(t *testing.T, cwd, command string) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"session_id": "s1",
		"cwd":        cwd,
		"tool_name":  "Bash",
		"tool_input": map[string]any{"command": command},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestHookDecisions(t *testing.T) {
	dir := t.TempDir()
	writeTempFile(t, dir, "q.sql", "SELECT 1;\n")
	writeTempFile(t, dir, "delete.sql", "DELETE FROM t;\n")

	cases := []struct {
		name   string
		input  string
		allow  bool
		reason string
	}{
		{"allowed select", `psql -c "SELECT 1"`, true, ""},
		{"denied delete", `psql -c "DELETE FROM users"`, false, "psql -c: DELETE is not allowed"},
		{"denied second statement", `psql -c "SELECT 1" -c "DROP TABLE t"`, false, "psql -c: only SELECT"},
		{"docker exec select", `docker exec -it db psql -U app -d app -c "SELECT 1"`, true, ""},
		{"docker compose exec delete", `docker compose exec -T db psql -c "DELETE FROM x"`, false, "DELETE is not allowed"},
		{"docker heredoc select", "docker exec -i db psql -U app <<'SQL'\nSELECT 1;\nSELECT 2;\nSQL", true, ""},
		{"docker heredoc update", "docker exec -i db psql -U app <<'SQL'\nUPDATE t SET a = 1;\nSQL", false, "UPDATE is not allowed"},
		{"interactive docker psql", `docker exec -it db psql -U app`, false, "interactive psql is not allowed"},
		{"variable command", `psql -c "$Q"`, false, "SQL is not literal"},
		{"assembled psql executable", `P=ps; ${P}ql -c "DROP TABLE t"`, false, "cannot rule out a psql call"},
		{"assembled psql through docker", `P=ps; docker exec db ${P}ql -c "DROP TABLE t"`, false, "cannot rule out a psql call"},
		{"dynamic shell script", `sh -c "$SCRIPT"`, false, "cannot rule out a psql call"},
		{"dynamic eval script", `eval "$SCRIPT"`, false, "cannot rule out a psql call"},
		{"pipe into psql", `cat q.sql | psql`, false, "SQL comes from a pipe"},
		{"nohup", `nohup psql -c "DELETE FROM t"`, false, "nohup"},
		{"watch", `watch psql -c "DELETE FROM t"`, false, "watch"},
		{"stdbuf", `stdbuf -oL psql -c "DELETE FROM t"`, false, "stdbuf"},
		{"find -exec", `find . -name x -exec psql -c "DELETE FROM t" \;`, false, "find"},
		{"docker run", `docker run --rm postgres psql -h db -c "DELETE FROM t"`, false, "docker"},
		{"docker compose run", `docker compose run db psql -c "DELETE FROM t"`, false, "docker"},
		{"kubectl exec", `kubectl exec pod -- psql -c "DELETE FROM t"`, false, "kubectl"},
		{"ssh", `ssh host "psql -c 'DELETE FROM t'"`, false, "ssh"},
		{"bash heredoc script", "bash <<'EOF'\npsql -c \"DELETE FROM t\"\nEOF", false, "DELETE is not allowed"},
		{"sh heredoc script in docker exec", "docker exec -i db sh <<EOF\npsql -c \"DELETE FROM t\"\nEOF", false, "DELETE is not allowed"},
		{"psql reading the rest of a heredoc script", "bash <<'EOF'\npsql\nDELETE FROM t;\nEOF", false, "psql stdin"},
		{"bash heredoc script select", "bash <<'EOF'\npsql -c \"SELECT 1\"\nEOF", true, ""},
		{"script piped into sh", `echo "psql -c 'DELETE FROM t'" | sh`, false, "pipe"},
		{"output file", `psql -c "SELECT 1" -o ~/.zshrc`, false, "psql -o writes a file"},
		{"log file", `psql -c "SELECT 1" --log-file=/tmp/x`, false, "psql --log-file writes a file"},
		{"git message mentions psql", `git commit -m "add psql hook"`, true, ""},
		{"redirect overrides pipe", `cat q.sql | psql < delete.sql`, false, "DELETE is not allowed"},
		{"psql file", `psql -f q.sql`, true, ""},
		{"psql file denied", `psql -f delete.sql`, false, "DELETE is not allowed"},
		{"docker exec file", `docker exec db psql -f /tmp/q.sql`, false, "cannot read files inside a container"},
		{"stdin file in docker exec", `docker exec -i db psql < q.sql`, true, ""},
		{"sh -c", `sh -c "psql -c 'DROP TABLE t'"`, false, "only SELECT"},
		{"bash -c substitution", `bash -c 'echo $(psql -c "DELETE FROM t")'`, false, "DELETE is not allowed"},
		{"docker exec sh -c", `docker exec db sh -c "psql -c 'DELETE FROM t'"`, false, "DELETE is not allowed"},
		{"rtk", `rtk psql -c "DELETE FROM t"`, false, "DELETE is not allowed"},
		{"sudo", `sudo -u postgres psql -c "SELECT 1"`, true, ""},
		{"homebrew path", `/opt/homebrew/opt/libpq/bin/psql -c "TRUNCATE t"`, false, "only SELECT"},
		{"describe", `psql -c '\dt'`, true, ""},
		{"copy meta", `psql -c '\copy t to file'`, false, `meta-command \copy is not allowed`},
		{"shell meta", `psql -c '\! rm -rf /'`, false, `meta-command \! is not allowed`},
		{"backtick in echo", "psql -c \"\\echo \\`id\\`\"", false, "backtick"},
		{"gexec in heredoc", "psql <<'SQL'\nSELECT 'DROP TABLE t' \\gexec\nSQL", false, `meta-command \gexec is not allowed`},
		{"variables", `psql -v x=1 -c "SELECT 1"`, false, "psql -v is not allowed"},
		{"unknown option", `psql -Z -c "SELECT 1"`, false, "unsupported psql option"},
		{"ls", `ls -la`, true, ""},
		{"git status", `git status`, true, ""},
		{"variable data argument", `echo "$MESSAGE"`, true, ""},
		{"echo argument", `echo psql is great`, true, ""},
		{"empty command", ``, true, ""},
		{"unparsable without psql", `ls (`, true, ""},
		{"unparsable with psql", `psql -c "SELECT 1" (`, false, "cannot parse"},
		{"unknown wrapper option", `docker exec -Z db psql -c "SELECT 1"`, false, "docker exec"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run([]string{"hook"}, strings.NewReader(hookJSON(t, dir, tc.input)), &stdout, &stderr)
			if code != 0 {
				t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
			}
			if tc.allow {
				if stdout.Len() != 0 {
					t.Fatalf("stdout = %q, want nothing for an allowed command", stdout.String())
				}
				return
			}
			decision := decodeDeny(t, stdout.String())
			if !strings.Contains(decision.PermissionDecisionReason, tc.reason) {
				t.Errorf("reason = %q, want it to contain %q", decision.PermissionDecisionReason, tc.reason)
			}
		})
	}
}

func TestHookDenyOutputFormat(t *testing.T) {
	var stdout bytes.Buffer
	code := Run([]string{"hook"}, strings.NewReader(hookJSON(t, "", `psql -c "DELETE FROM t"`)), &stdout, io.Discard)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	var raw map[string]map[string]string
	if err := json.Unmarshal(stdout.Bytes(), &raw); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout.String())
	}
	got := raw["hookSpecificOutput"]
	want := map[string]string{
		"hookEventName":            "PreToolUse",
		"permissionDecision":       "deny",
		"permissionDecisionReason": "dbguardian: psql -c: DELETE is not allowed",
	}
	if len(got) != len(want) {
		t.Fatalf("hookSpecificOutput = %v, want exactly %v", got, want)
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s = %q, want %q", key, got[key], value)
		}
	}
}

func TestHookNonBashToolIsAllowed(t *testing.T) {
	input := `{"tool_name":"Read","tool_input":{"file_path":"/x"}}`
	var stdout bytes.Buffer
	if code := Run([]string{"hook"}, strings.NewReader(input), &stdout, io.Discard); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want nothing", stdout.String())
	}
}

func TestHookFailsClosed(t *testing.T) {
	cases := []struct {
		name   string
		input  io.Reader
		reason string
	}{
		{"invalid JSON", strings.NewReader(`{"tool_name":`), "invalid hook input"},
		{"empty input", strings.NewReader(``), "invalid hook input"},
		{"JSON null", strings.NewReader(`null`), "not a JSON object"},
		{"JSON array", strings.NewReader(`[1]`), "invalid hook input"},
		{"missing tool_input", strings.NewReader(`{"tool_name":"Bash"}`), "no Bash command"},
		{"missing command", strings.NewReader(`{"tool_name":"Bash","tool_input":{}}`), "no Bash command"},
		{"command is not a string", strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":5}}`), "invalid hook input"},
		{"read failure", failingReader{}, "cannot read hook input"},
		{"panic while reading", panickingReader{}, "internal error: boom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run([]string{"hook"}, tc.input, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("exit code = %d, want 0 (stderr %q)", code, stderr.String())
			}
			decision := decodeDeny(t, stdout.String())
			if !strings.Contains(decision.PermissionDecisionReason, tc.reason) {
				t.Errorf("reason = %q, want it to contain %q", decision.PermissionDecisionReason, tc.reason)
			}
		})
	}
}

func TestHookEmptyCommandIsAllowed(t *testing.T) {
	var stdout bytes.Buffer
	code := Run([]string{"hook"}, strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":""}}`), &stdout, io.Discard)
	if code != 0 || stdout.Len() != 0 {
		t.Errorf("exit code = %d, stdout = %q; want 0 and nothing", code, stdout.String())
	}
}

type deny struct {
	PermissionDecision       string `json:"permissionDecision"`
	PermissionDecisionReason string `json:"permissionDecisionReason"`
}

func decodeDeny(t *testing.T, stdout string) deny {
	t.Helper()
	var out struct {
		HookSpecificOutput struct {
			HookEventName string `json:"hookEventName"`
			deny
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("stdout %q is not a deny decision: %v", stdout, err)
	}
	if out.HookSpecificOutput.PermissionDecision != "deny" {
		t.Fatalf("permissionDecision = %q, want deny", out.HookSpecificOutput.PermissionDecision)
	}
	if out.HookSpecificOutput.HookEventName != "PreToolUse" {
		t.Fatalf("hookEventName = %q, want PreToolUse", out.HookSpecificOutput.HookEventName)
	}
	return out.HookSpecificOutput.deny
}

func writeTempFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
