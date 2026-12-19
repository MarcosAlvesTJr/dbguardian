package psql

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MarcosAlvesTJr/dbguardian/internal/shell"
)

func lit(value string) shell.Word {
	return shell.Word{Value: value, Literal: true, Raw: value}
}

func expansion(raw string) shell.Word {
	return shell.Word{Raw: raw}
}

func args(values ...string) []shell.Word {
	words := make([]shell.Word, len(values))
	for i, v := range values {
		words[i] = lit(v)
	}
	return words
}

func heredoc(body string) shell.Stdin {
	return shell.Stdin{Kind: shell.StdinHeredoc, Word: lit(body)}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

type checkCase struct {
	name   string
	inv    shell.Invocation
	allow  bool
	reason string
}

func runCases(t *testing.T, cwd string, cases []checkCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Check(tc.inv, cwd)
			if tc.allow {
				if err != nil {
					t.Fatalf("denied with %q, want allowed", err)
				}
				return
			}
			if err == nil {
				t.Fatal("allowed, want deny")
			}
			if !strings.Contains(err.Error(), tc.reason) {
				t.Errorf("reason = %q, want it to contain %q", err, tc.reason)
			}
		})
	}
}

func TestCheckOptions(t *testing.T) {
	runCases(t, t.TempDir(), []checkCase{
		{"command", shell.Invocation{Args: args("-c", "SELECT 1")}, true, ""},
		{"delete", shell.Invocation{Args: args("-c", "DELETE FROM users")}, false, "psql -c: DELETE is not allowed"},
		{"two commands, second denied", shell.Invocation{Args: args("-c", "SELECT 1", "-c", "DROP TABLE t")}, false, "psql -c: only SELECT"},
		{"command attached", shell.Invocation{Args: args("-cSELECT 1")}, true, ""},
		{"command long with equals", shell.Invocation{Args: args("--command=SELECT 1")}, true, ""},
		{"command long separate", shell.Invocation{Args: args("--command", "SELECT 1")}, true, ""},
		{"combined short flags", shell.Invocation{Args: args("-At", "-c", "SELECT 1")}, true, ""},
		{"combined flags ending in value", shell.Invocation{Args: args("-Ac", "SELECT 1")}, true, ""},
		{"connection options", shell.Invocation{Args: args("-h", "localhost", "-p", "5432", "-U", "app", "-d", "app", "-c", "SELECT 1")}, true, ""},
		{"connection long options", shell.Invocation{Args: args("--host=localhost", "--port", "5432", "--username=app", "--dbname", "app", "-c", "SELECT 1")}, true, ""},
		{"positional arguments", shell.Invocation{Args: args("app", "app_user", "-c", "SELECT 1")}, true, ""},
		{"long flags", shell.Invocation{Args: args("--no-psqlrc", "--tuples-only", "--no-align", "--quiet", "-c", "SELECT 1")}, true, ""},
		{"output option", shell.Invocation{Args: args("-o", "out.txt", "-c", "SELECT 1")}, false, "psql -o writes a file"},
		{"output option attached", shell.Invocation{Args: args("-oout.txt", "-c", "SELECT 1")}, false, "psql -o writes a file"},
		{"output long option", shell.Invocation{Args: args("--output=out.txt", "-c", "SELECT 1")}, false, "psql --output writes a file"},
		{"log file option", shell.Invocation{Args: args("-L", "log.txt", "-c", "SELECT 1")}, false, "psql -L writes a file"},
		{"log file long option", shell.Invocation{Args: args("--log-file", "log.txt", "-c", "SELECT 1")}, false, "psql --log-file writes a file"},
		{"pset option", shell.Invocation{Args: args("-P", "format=unaligned", "-c", "SELECT 1")}, true, ""},
		{"non-literal connection value", shell.Invocation{Args: []shell.Word{lit("-h"), expansion(`"$HOST"`), lit("-c"), lit("SELECT 1")}}, true, ""},
		{"non-literal command", shell.Invocation{Args: []shell.Word{lit("-c"), expansion(`"$Q"`)}}, false, "psql -c: SQL is not literal"},
		{"non-literal positional", shell.Invocation{Args: []shell.Word{expansion(`"$DB"`), lit("-c"), lit("SELECT 1")}}, false, "is not literal"},
		{"variable substitution", shell.Invocation{Args: args("-v", "x=1", "-c", "SELECT 1")}, false, "psql -v is not allowed"},
		{"long variable", shell.Invocation{Args: args("--set", "x=1", "-c", "SELECT 1")}, false, "psql --set is not allowed"},
		{"single step", shell.Invocation{Args: args("-s", "-c", "SELECT 1")}, false, "psql -s is interactive"},
		{"unknown option", shell.Invocation{Args: args("-Z", "-c", "SELECT 1")}, false, "unsupported psql option -Z"},
		{"unknown long option", shell.Invocation{Args: args("--list", "-c", "SELECT 1")}, false, "unsupported psql option --list"},
		{"unknown long option with value", shell.Invocation{Args: args("--foo=1", "-c", "SELECT 1")}, false, "unsupported psql option --foo=1"},
		{"flag with value", shell.Invocation{Args: args("--quiet=1", "-c", "SELECT 1")}, false, "unsupported psql option --quiet=1"},
		{"abbreviated long option", shell.Invocation{Args: args("--comm=DELETE FROM t")}, false, "unsupported psql option --comm"},
		{"option missing value", shell.Invocation{Args: args("-c")}, false, "psql option -c needs a value"},
		{"double dash makes -c positional", shell.Invocation{Args: args("--", "app", "-c", "SELECT 1")}, false, "interactive psql is not allowed"},
		{"no sql at all", shell.Invocation{}, false, "interactive psql is not allowed"},
		{"meta command in -c", shell.Invocation{Args: args("-c", `\dt`)}, true, ""},
		{"copy in -c", shell.Invocation{Args: args("-c", `\copy t to file`)}, false, `meta-command \copy is not allowed`},
		{"shell in -c", shell.Invocation{Args: args("-c", `\! rm -rf /`)}, false, `meta-command \! is not allowed`},
		{"backtick echo", shell.Invocation{Args: args("-c", "\\echo `id`")}, false, "backtick"},
		{"stdin ignored when -c is given", shell.Invocation{Args: args("-c", "SELECT 1"), Stdin: shell.Stdin{Kind: shell.StdinPipe}}, true, ""},
		{"stdin file ignored when -c is given", shell.Invocation{Args: args("-c", "SELECT 1"), Stdin: shell.Stdin{Kind: shell.StdinFile, Word: lit("missing.sql")}}, true, ""},
	})
}

func TestCheckStdin(t *testing.T) {
	runCases(t, t.TempDir(), []checkCase{
		{"heredoc select", shell.Invocation{Stdin: heredoc("SELECT 1;\nSELECT 2;\n")}, true, ""},
		{"heredoc update", shell.Invocation{Stdin: heredoc("UPDATE t SET a = 1;\n")}, false, "psql stdin: UPDATE is not allowed"},
		{"heredoc not literal", shell.Invocation{Stdin: shell.Stdin{Kind: shell.StdinHeredoc, Word: expansion("SELECT $x;\n")}}, false, "psql stdin: SQL is not literal"},
		{"heredoc with meta command", shell.Invocation{Stdin: heredoc("SELECT 1 \\gexec\n")}, false, `meta-command \gexec is not allowed`},
		{"heredoc with meta describe", shell.Invocation{Stdin: heredoc("\\dt\n")}, true, ""},
		{"here string", shell.Invocation{Stdin: shell.Stdin{Kind: shell.StdinHereString, Word: lit("SELECT 1")}}, true, ""},
		{"here string with delete", shell.Invocation{Stdin: shell.Stdin{Kind: shell.StdinHereString, Word: lit("DELETE FROM t")}}, false, "DELETE is not allowed"},
		{"here string not literal", shell.Invocation{Stdin: shell.Stdin{Kind: shell.StdinHereString, Word: expansion(`"$Q"`)}}, false, "SQL is not literal"},
		{"pipe", shell.Invocation{Stdin: shell.Stdin{Kind: shell.StdinPipe}}, false, "SQL comes from a pipe"},
		{"pipe with dash file", shell.Invocation{Args: args("-f", "-"), Stdin: shell.Stdin{Kind: shell.StdinPipe}}, false, "SQL comes from a pipe"},
		{"no stdin", shell.Invocation{}, false, "interactive psql is not allowed"},
		{"stdin file missing", shell.Invocation{Stdin: shell.Stdin{Kind: shell.StdinFile, Word: lit("missing.sql")}}, false, "cannot read missing.sql"},
		{"stdin file not a regular file", shell.Invocation{Stdin: shell.Stdin{Kind: shell.StdinFile, Word: lit("/dev/null")}}, false, "not a regular file"},
		{"stdin file not literal", shell.Invocation{Stdin: shell.Stdin{Kind: shell.StdinFile, Word: expansion(`"$F"`)}}, false, "psql stdin: file name is not literal"},
		{"unsupported redirect", shell.Invocation{Stdin: shell.Stdin{Kind: shell.StdinUnsupported}}, false, "unsupported stdin redirect"},
		{"dash file in container reads stdin", shell.Invocation{Args: args("-f", "-"), Container: true, Stdin: heredoc("SELECT 1;\n")}, true, ""},
	})
}

func TestCheckFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "select.sql", "SELECT 1;\nSELECT 2;\n")
	writeFile(t, dir, "delete.sql", "DELETE FROM t;\n")
	writeFile(t, dir, "meta.sql", "\\copy t to '/tmp/x'\n")
	writeFile(t, dir, "empty.sql", "-- nothing\n")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	stdinFile := func(name string) shell.Stdin {
		return shell.Stdin{Kind: shell.StdinFile, Word: lit(name)}
	}

	runCases(t, dir, []checkCase{
		{"file allowed", shell.Invocation{Args: args("-f", "select.sql")}, true, ""},
		{"file denied", shell.Invocation{Args: args("-f", "delete.sql")}, false, "psql -f delete.sql: DELETE is not allowed"},
		{"file with copy", shell.Invocation{Args: args("-f", "meta.sql")}, false, `meta-command \copy is not allowed`},
		{"file empty", shell.Invocation{Args: args("-f", "empty.sql")}, false, "no SQL found"},
		{"file long option", shell.Invocation{Args: args("--file=select.sql")}, true, ""},
		{"file and command both checked", shell.Invocation{Args: args("-f", "select.sql", "-c", "DELETE FROM t")}, false, "psql -c: DELETE is not allowed"},
		{"file missing", shell.Invocation{Args: args("-f", "missing.sql")}, false, "cannot read missing.sql"},
		{"file is a directory", shell.Invocation{Args: args("-f", "sub")}, false, "not a regular file"},
		{"file not literal", shell.Invocation{Args: []shell.Word{lit("-f"), expansion(`"$F"`)}}, false, "file name is not literal"},
		{"file inside container", shell.Invocation{Args: args("-f", "/tmp/q.sql"), Container: true}, false, "cannot read files inside a container"},
		{"file inside container with host name", shell.Invocation{Args: args("-f", "select.sql"), Container: true}, false, "cannot read files inside a container"},
		{"stdin file read on host for container", shell.Invocation{Container: true, Stdin: stdinFile("select.sql")}, true, ""},
		{"stdin file denied for container", shell.Invocation{Container: true, Stdin: stdinFile("delete.sql")}, false, "DELETE is not allowed"},
	})
}

func TestCheckResolvesRelativePathsAgainstCwd(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "q.sql", "SELECT 1;\n")
	if err := Check(shell.Invocation{Args: args("-f", "q.sql")}, dir); err != nil {
		t.Errorf("relative path: %v", err)
	}
	if err := Check(shell.Invocation{Args: args("-f", filepath.Join(dir, "q.sql"))}, t.TempDir()); err != nil {
		t.Errorf("absolute path: %v", err)
	}
	if err := Check(shell.Invocation{Args: args("-f", "q.sql")}, t.TempDir()); err == nil {
		t.Error("file from another directory was read")
	}
}
