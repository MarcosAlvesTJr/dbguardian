package shell

import (
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	cases := []struct {
		name   string
		cmd    string
		psql   int    // number of psql calls found
		deny   bool   // Find returns an error
		reason string // substring of the error
	}{
		{"plain", `psql -c "SELECT 1"`, 1, false, ""},
		{"pipeline", `echo hi | psql -c "SELECT 1"`, 1, false, ""},
		{"and list", `true && psql -c "SELECT 1"`, 1, false, ""},
		{"or list", `false || psql -c "SELECT 1"`, 1, false, ""},
		{"semicolon", `ls; psql -c "SELECT 1"`, 1, false, ""},
		{"subshell", `(psql -c "SELECT 1")`, 1, false, ""},
		{"block", `{ psql -c "SELECT 1"; }`, 1, false, ""},
		{"if body", `if true; then psql -c "SELECT 1"; fi`, 1, false, ""},
		{"for body", `for i in 1 2; do psql -c "SELECT $i"; done`, 1, false, ""},
		{"while body", `while false; do psql -c "SELECT 1"; done`, 1, false, ""},
		{"case body", `case x in x) psql -c "SELECT 1";; esac`, 1, false, ""},
		{"function body", `f() { psql -c "SELECT 1"; }; f`, 1, false, ""},
		{"command substitution", `echo $(psql -c "SELECT 1")`, 1, false, ""},
		{"backticks", "echo `psql -c \"SELECT 1\"`", 1, false, ""},
		{"process substitution", `cat <(psql -c "SELECT 1")`, 1, false, ""},
		{"assignment substitution", `X=$(psql -c "SELECT 1") ls`, 1, false, ""},
		{"path to psql", `/opt/homebrew/opt/libpq/bin/psql -c "SELECT 1"`, 1, false, ""},
		{"no psql", `ls -la`, 0, false, ""},
		{"git status", `git status`, 0, false, ""},
		{"echo argument", `echo psql is great`, 0, false, ""},
		{"empty command", ``, 0, false, ""},

		{"docker exec -it", `docker exec -it db psql -U app -d app -c "SELECT 1"`, 1, false, ""},
		{"docker exec option value", `docker exec -e FOO=1 -u root -w /tmp db psql -c "SELECT 1"`, 1, false, ""},
		{"docker exec long options", `docker exec --env=A=1 --user postgres --privileged db psql -c "SELECT 1"`, 1, false, ""},
		{"docker exec combined short", `docker exec -itu root db psql -c "SELECT 1"`, 1, false, ""},
		{"docker exec option end", `docker exec -- db psql -c "SELECT 1"`, 1, false, ""},
		{"docker compose exec -T", `docker compose exec -T db psql -c "SELECT 1"`, 1, false, ""},
		{"docker compose exec index", `docker compose exec --index 2 -e A=1 db psql -c "SELECT 1"`, 1, false, ""},
		{"docker-compose exec", `docker-compose exec db psql -c "SELECT 1"`, 1, false, ""},
		{"podman exec", `podman exec db psql -c "SELECT 1"`, 1, false, ""},
		{"docker run is not a wrapper", `docker run --rm postgres ls`, 0, false, ""},
		{"docker exec unknown option", `docker exec -Z db psql -c "SELECT 1"`, 0, true, "docker exec"},
		{"docker exec without psql", `docker exec db ls -la`, 0, false, ""},
		{"docker exec non-literal subcommand", `docker $SUB db psql -c "SELECT 1"`, 0, true, "not literal"},
		{"docker exec non-literal subcommand without psql", `docker $SUB db ls`, 0, false, ""},
		{"env", `env -i FOO=1 psql -c "SELECT 1"`, 1, false, ""},
		{"env -u", `env -u HOME psql -c "SELECT 1"`, 1, false, ""},
		{"sudo -u", `sudo -u postgres psql -c "SELECT 1"`, 1, false, ""},
		{"sudo -E -H", `sudo -E -H psql -c "SELECT 1"`, 1, false, ""},
		{"timeout", `timeout 10s psql -c "SELECT 1"`, 1, false, ""},
		{"timeout with options", `timeout -k 1 -s KILL 10 psql -c "SELECT 1"`, 1, false, ""},
		{"time -p", `time -p psql -c "SELECT 1"`, 1, false, ""},
		{"nice -n", `nice -n 5 psql -c "SELECT 1"`, 1, false, ""},
		{"nice numeric", `nice -5 psql -c "SELECT 1"`, 1, false, ""},
		{"command", `command psql -c "SELECT 1"`, 1, false, ""},
		{"command -v lookup", `command -v psql`, 0, false, ""},
		{"exec", `exec psql -c "SELECT 1"`, 1, false, ""},
		{"rtk", `rtk psql -c "SELECT 1"`, 1, false, ""},
		{"rtk docker exec", `rtk docker exec db psql -c "SELECT 1"`, 1, false, ""},
		{"nested wrappers", `rtk docker exec db sudo -u postgres psql -c "SELECT 1"`, 1, false, ""},
		{"wrapper unknown option", `sudo -Z psql -c "SELECT 1"`, 0, true, "wrapper"},
		{"xargs with psql", `ls | xargs psql -c "SELECT 1"`, 0, true, "xargs"},
		{"xargs with psql in a script", `xargs sh -c 'psql -c "DELETE FROM t"'`, 0, true, "xargs"},
		{"xargs without psql", `ls | xargs rm`, 0, false, ""},

		{"sh -c", `sh -c "psql -c 'SELECT 1'"`, 1, false, ""},
		{"bash -c with substitution", `bash -c 'echo $(psql -c "SELECT 1")'`, 1, false, ""},
		{"zsh -c", `zsh -c "psql -c 'SELECT 1'"`, 1, false, ""},
		{"sh -lc", `sh -lc "psql -c 'SELECT 1'"`, 1, false, ""},
		{"sh -c inside docker exec", `docker exec db sh -c "psql -c 'SELECT 1'"`, 1, false, ""},
		{"sh -c without psql", `sh -c "ls -la"`, 0, false, ""},
		{"sh -c not literal without psql", `sh -c "$CMD"`, 0, true, "not literal"},
		{"sh -c not literal with psql", `sh -c "$(psql -c 'SELECT 1')"`, 0, true, "not literal"},
		{"sh -c script that does not parse with psql", `sh -c "psql -c ('"`, 0, true, "parsed"},
		{"sh script file is not read", `sh ./run.sh`, 0, false, ""},
		{"eval", `eval "psql -c 'SELECT 1'"`, 1, false, ""},
		{"eval not literal", `eval "$CMD"`, 0, true, "not literal"},
		{"eval not literal with psql", `eval "$(psql -c 'SELECT 1')"`, 0, true, "not literal"},

		{"variable command with psql text", `$CMD -c "SELECT 1"; echo psql`, 0, true, "not literal"},
		{"variable command without psql", `$CMD -c "SELECT 1"`, 0, true, "not literal"},
		{"assembled psql name", `P=ps; ${P}ql -c "DROP TABLE t"`, 0, true, "command name is not literal"},
		{"assembled psql name in wrapper", `P=ps; docker exec db ${P}ql -c "DROP TABLE t"`, 0, true, "command name is not literal"},
		{"dynamic shell script", `sh -c "$SCRIPT"`, 0, true, "script is not literal"},
		{"dynamic eval script", `eval "$SCRIPT"`, 0, true, "eval argument is not literal"},
		{"variable data argument", `echo "$MESSAGE"`, 0, false, ""},

		{"unparsable with psql", `psql -c "SELECT 1" &&& (`, 0, true, "cannot parse"},
		{"unparsable without psql", `ls -la (`, 0, false, ""},

		{"heredoc into psql", "psql <<'SQL'\nSELECT 1;\nSQL\n", 1, false, ""},
		{"heredoc into docker exec", "docker exec -i db psql -U app <<'SQL'\nSELECT 1;\nSELECT 2;\nSQL\n", 1, false, ""},
		{"heredoc inherited through sh -c", "docker exec -i db sh -c \"psql\" <<'SQL'\nSELECT 1;\nSQL\n", 1, false, ""},
		{"pipe into psql", `cat q.sql | psql`, 1, false, ""},

		{"nohup", `nohup psql -c "DELETE FROM t"`, 0, true, "nohup"},
		{"watch", `watch psql -c "DELETE FROM t"`, 0, true, "watch"},
		{"stdbuf", `stdbuf -oL psql -c "DELETE FROM t"`, 0, true, "stdbuf"},
		{"find -exec", `find . -name x -exec psql -c "DELETE FROM t" \;`, 0, true, "find"},
		{"docker run", `docker run --rm postgres psql -h db -c "DELETE FROM t"`, 0, true, "docker"},
		{"docker compose run", `docker compose run db psql -c "DELETE FROM t"`, 0, true, "docker"},
		{"docker-compose run", `docker-compose run db psql -c "DELETE FROM t"`, 0, true, "docker-compose"},
		{"kubectl exec", `kubectl exec pod -- psql -c "DELETE FROM t"`, 0, true, "kubectl"},
		{"ssh", `ssh host "psql -c 'DELETE FROM t'"`, 0, true, "ssh"},
		{"psql path as argument", `nohup /usr/bin/psql -c "SELECT 1"`, 0, true, "nohup"},
		{"unknown command without psql", `nohup ls -la`, 0, false, ""},
		{"docker run without psql", `docker run --rm alpine ls`, 0, false, ""},
		{"echo mentions psql", `echo psql is great`, 0, false, ""},
		{"git message mentions psql", `git commit -m "add psql hook"`, 0, false, ""},
		{"grep for psql", `grep -rn psql internal`, 0, false, ""},
		{"psql in a longer word", `nohup cat psql-notes.md`, 0, false, ""},
		{"relative path containing psql", `go test ./internal/psql/...`, 0, false, ""},
		{"relative path containing psql for an unknown command", `nohup ls internal/psql`, 0, false, ""},
		{"directory named psql", `cd psql && mkdir psql`, 0, false, ""},
		{"pull request title mentions psql", `gh pr create --title "add psql hook"`, 0, false, ""},
		{"psql after a separator in a string", `ssh host "cd /tmp; psql -c 'SELECT 1'"`, 0, true, "ssh"},

		{"bash heredoc script", "bash <<'EOF'\npsql -c \"DELETE FROM t\"\nEOF\n", 1, false, ""},
		{"sh heredoc script in docker exec", "docker exec -i db sh <<EOF\npsql -c \"DELETE FROM t\"\nEOF\n", 1, false, ""},
		{"bash here-string script", `bash <<< "psql -c 'SELECT 1'"`, 1, false, ""},
		{"bash heredoc script without psql", "bash <<'EOF'\nls -la\nEOF\n", 0, false, ""},
		{"bash heredoc script not literal", "bash <<EOF\npsql -c \"$Q\"\nEOF\n", 0, true, "not literal"},
		{"script piped into sh", `echo "psql -c 'DELETE FROM t'" | sh`, 0, true, "pipe"},
		{"script without psql piped into sh", `echo "ls -la" | sh`, 0, false, ""},
		{"interactive shell", `docker exec -it db bash`, 0, false, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls, err := Find(tc.cmd, "psql")
			if tc.deny {
				if err == nil {
					t.Fatalf("Find(%q) allowed, want deny", tc.cmd)
				}
				if !strings.Contains(err.Error(), tc.reason) {
					t.Errorf("reason = %q, want it to contain %q", err, tc.reason)
				}
				return
			}
			if err != nil {
				t.Fatalf("Find(%q) denied with %q, want allow", tc.cmd, err)
			}
			if len(calls) != tc.psql {
				t.Errorf("found %d psql calls, want %d", len(calls), tc.psql)
			}
		})
	}
}

func TestFindInvocationDetails(t *testing.T) {
	calls, err := Find(`docker exec -i db psql -U app <<'SQL'`+"\nSELECT 1;\nSQL\n", "psql")
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("found %d calls, want 1", len(calls))
	}
	call := calls[0]
	if !call.Container {
		t.Error("Container = false, want true")
	}
	if call.Stdin.Kind != StdinHeredoc || !call.Stdin.Word.Literal || call.Stdin.Word.Value != "SELECT 1;\n" {
		t.Errorf("Stdin = %+v, want a literal heredoc body", call.Stdin)
	}
	if len(call.Args) != 2 || call.Args[0].Value != "-U" || call.Args[1].Value != "app" {
		t.Errorf("Args = %+v", call.Args)
	}

	calls, err = Find(`cat q.sql | psql -c "SELECT 1"`, "psql")
	if err != nil {
		t.Fatal(err)
	}
	if calls[0].Stdin.Kind != StdinPipe {
		t.Errorf("Stdin.Kind = %v, want StdinPipe", calls[0].Stdin.Kind)
	}

	calls, err = Find(`psql -c "SELECT 1" < q.sql`, "psql")
	if err != nil {
		t.Fatal(err)
	}
	if calls[0].Stdin.Kind != StdinFile || calls[0].Stdin.Word.Value != "q.sql" {
		t.Errorf("Stdin = %+v, want file q.sql", calls[0].Stdin)
	}
}

func TestFindLiteralWords(t *testing.T) {
	cases := []struct {
		name    string
		word    string // the psql argument
		literal bool
		value   string
	}{
		{"plain", `SELECT`, true, "SELECT"},
		{"single quoted", `'SELECT 1'`, true, "SELECT 1"},
		{"double quoted", `"SELECT 'a'"`, true, "SELECT 'a'"},
		{"escaped double quote", `"a\"b"`, true, `a"b`},
		{"escaped dollar in double quotes", `"\$x"`, true, "$x"},
		{"backslash kept in double quotes", `"a\nb"`, true, `a\nb`},
		{"escaped space", `a\ b`, true, "a b"},
		{"concatenated quotes", `"SEL"'ECT'`, true, "SELECT"},
		{"parameter", `$Q`, false, ""},
		{"braced parameter", `"${Q}"`, false, ""},
		{"command substitution", `$(id)`, false, ""},
		{"backticks", "`id`", false, ""},
		{"arithmetic", `$((1+1))`, false, ""},
		{"ansi-c quoting", `$'SELECT'`, false, ""},
		{"locale quoting", `$"SELECT"`, false, ""},
		{"glob star", `*.sql`, false, ""},
		{"glob question", `q?.sql`, false, ""},
		{"glob bracket", `arr[1]`, false, ""},
		{"brace expansion", `{a,b}`, false, ""},
		{"tilde", `~/q.sql`, false, ""},
		{"escaped glob", `a\*b`, true, "a*b"},
		{"quoted glob", `"*.sql"`, true, "*.sql"},
		{"tilde not at start", `a~b`, true, "a~b"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls, err := Find("psql "+tc.word, "psql")
			if err != nil {
				t.Fatal(err)
			}
			if len(calls) != 1 || len(calls[0].Args) != 1 {
				t.Fatalf("calls = %+v", calls)
			}
			got := calls[0].Args[0]
			if got.Literal != tc.literal {
				t.Errorf("Literal = %v, want %v", got.Literal, tc.literal)
			}
			if tc.literal && got.Value != tc.value {
				t.Errorf("Value = %q, want %q", got.Value, tc.value)
			}
		})
	}
}

func TestFindHeredocBodies(t *testing.T) {
	cases := []struct {
		name    string
		script  string
		literal bool
		value   string
	}{
		{"quoted delimiter keeps expansion text", "psql <<'SQL'\nSELECT '$x' || $(id);\nSQL\n", true, "SELECT '$x' || $(id);\n"},
		{"quoted delimiter keeps backslashes", "psql <<\"SQL\"\nSELECT 'a\\nb';\nSQL\n", true, "SELECT 'a\\nb';\n"},
		{"unquoted without expansion", "psql <<SQL\nSELECT * FROM t WHERE a = 'x';\nSQL\n", true, "SELECT * FROM t WHERE a = 'x';\n"},
		{"unquoted escapes", "psql <<SQL\nSELECT \\$x;\nSQL\n", true, "SELECT $x;\n"},
		{"unquoted parameter", "psql <<SQL\nSELECT $x;\nSQL\n", false, ""},
		{"unquoted command substitution", "psql <<SQL\nSELECT $(id);\nSQL\n", false, ""},
		{"unquoted backticks", "psql <<SQL\nSELECT `id`;\nSQL\n", false, ""},
		{"dash heredoc strips tabs", "psql <<-SQL\n\tSELECT 1;\n\tSQL\n", true, "SELECT 1;\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls, err := Find(tc.script, "psql")
			if err != nil {
				t.Fatal(err)
			}
			if len(calls) != 1 {
				t.Fatalf("found %d calls, want 1", len(calls))
			}
			got := calls[0].Stdin.Word
			if got.Literal != tc.literal {
				t.Errorf("Literal = %v, want %v", got.Literal, tc.literal)
			}
			if tc.literal && got.Value != tc.value {
				t.Errorf("Value = %q, want %q", got.Value, tc.value)
			}
		})
	}
}

func TestFindOtherProgram(t *testing.T) {
	cases := []struct {
		cmd   string
		calls int
		err   string
	}{
		{`dbguardian query --commit "DELETE FROM t WHERE id = 1"`, 1, ""},
		{`rtk /Users/me/go/bin/dbguardian query "SELECT 1"`, 1, ""},
		{`bash -c 'dbguardian query --commit "UPDATE t SET a = 1 WHERE id = 1"'`, 1, ""},
		{"bash <<'EOF'\ndbguardian query --commit 'DELETE FROM t WHERE id = 1'\nEOF", 1, ""},
		{`psql -c "SELECT 1"`, 0, ""},
		{`nohup dbguardian query --commit "DELETE FROM t WHERE id = 1"`, 0, "dbguardian passed to nohup cannot be checked"},
		{`$CMD query --commit "DELETE FROM t WHERE id = 1"; echo dbguardian`, 0, "command name is not literal"},
	}
	for _, tc := range cases {
		calls, err := Find(tc.cmd, "dbguardian")
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("Find(%q) = %v, want error %q", tc.cmd, err, tc.err)
			}
			continue
		}
		if err != nil || len(calls) != tc.calls {
			t.Errorf("Find(%q) = %d calls, %v; want %d calls", tc.cmd, len(calls), err, tc.calls)
		}
	}
}
