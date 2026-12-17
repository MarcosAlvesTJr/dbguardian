package psql

import (
	"strings"
	"testing"
)

func TestCheckScriptAllows(t *testing.T) {
	cases := map[string]string{
		"select":                       "SELECT 1",
		"several selects":              "SELECT 1; SELECT 2;",
		"comment only line":            "-- note\nSELECT 1",
		"block comment":                "/* note */ SELECT 1",
		"nested block comment":         "/* a /* b */ c */ SELECT 1",
		"describe":                     `\dt`,
		"describe with plus":           `\dt+ public.*`,
		"describe after select":        "SELECT 1;\n\\d users",
		"list databases":               `\l+`,
		"conninfo":                     `\conninfo`,
		"expanded on":                  `\x on`,
		"expanded auto":                `\x auto`,
		"timing off":                   `\timing off`,
		"pset format":                  `\pset format aligned`,
		"pset tuples_only":             `\pset tuples_only on`,
		"echo":                         `\echo hello`,
		"qecho":                        `\qecho hello`,
		"quit":                         `\q`,
		"g without arguments":          "SELECT 1 \\g",
		"gx without arguments":         "SELECT 1 \\gx",
		"semicolon in string":          "SELECT 'a;b'",
		"escaped quote in string":      "SELECT 'it''s; fine'",
		"E string with backslash":      `SELECT E'it\'s; fine'`,
		"E string double backslash":    `SELECT E'a\\'; SELECT 2`,
		"standard string with slash":   `SELECT 'a\'; SELECT 2`,
		"quoted identifier":            `SELECT "a;b" FROM "t""x"`,
		"dollar quote":                 "SELECT $$a;b\\c$$",
		"tagged dollar quote":          "SELECT $body$ ; \\copy x $body$",
		"positional parameter":         "SELECT $1",
		"line comment with semicolon":  "SELECT 1 -- a; DELETE FROM t",
		"block comment with semicolon": "SELECT 1 /* ; DROP TABLE t */",
		"backslash in comment":         "SELECT 1 -- \\copy t to 'x'",
		"meta after statement":         "SELECT 1; \\dt",
		"meta separator then select":   `\dt\\SELECT 1`,
	}
	for name, script := range cases {
		t.Run(name, func(t *testing.T) {
			if err := checkScript(script); err != nil {
				t.Errorf("checkScript(%q) = %v, want allowed", script, err)
			}
		})
	}
}

func TestCheckScriptRejects(t *testing.T) {
	cases := []struct {
		name   string
		script string
		reason string
	}{
		{"delete", "DELETE FROM users", "DELETE is not allowed"},
		{"second statement", "SELECT 1; DROP TABLE t", "only SELECT"},
		{"second statement after comment", "SELECT 1; /* x */ DELETE FROM t", "DELETE is not allowed"},
		{"statement after semicolon in dollar quote", "SELECT $$;$$; DELETE FROM t", "DELETE is not allowed"},
		{"statement after E string", `SELECT E'\''; DELETE FROM t`, "DELETE is not allowed"},
		{"statement after quoted identifier", `SELECT "a"; UPDATE t SET a = 1`, "UPDATE is not allowed"},
		{"copy meta", `\copy t to file`, `meta-command \copy is not allowed`},
		{"shell meta", `\! rm -rf /`, `meta-command \! is not allowed`},
		{"include meta", `\i other.sql`, `meta-command \i is not allowed`},
		{"output meta", `\o /tmp/x`, `meta-command \o is not allowed`},
		{"gexec", "SELECT 'DROP TABLE t' \\gexec", `meta-command \gexec is not allowed`},
		{"gset", `SELECT 1 \gset x`, `meta-command \gset is not allowed`},
		{"g with file", `SELECT 1 \g out.txt`, `\g with arguments is not allowed`},
		{"set", `\set x 1`, `meta-command \set is not allowed`},
		{"connect", `\c other`, `meta-command \c is not allowed`},
		{"edit", `\e`, `meta-command \e is not allowed`},
		{"write", `\w file`, `meta-command \w is not allowed`},
		{"large object", `\lo_import x`, `meta-command \lo_import is not allowed`},
		{"pset output", `\pset output /tmp/x`, `\pset output /tmp/x is not allowed`},
		{"x with argument", `\x maybe`, `meta-command \x maybe is not allowed`},
		{"backtick in echo", "\\echo `id`", "backtick"},
		{"backtick in describe", "\\dt `id`", "backtick"},
		{"backtick in pset", "\\pset null `id`", "backtick"},
		{"empty", "", "no SQL found"},
		{"only comments", "-- nothing\n/* more */", "no SQL found"},
		{"only semicolons", " ; ; ", "no SQL found"},
		{"unterminated string", "SELECT 'abc", "invalid SQL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkScript(tc.script)
			if err == nil {
				t.Fatalf("checkScript(%q) allowed, want deny", tc.script)
			}
			if !strings.Contains(err.Error(), tc.reason) {
				t.Errorf("reason = %q, want it to contain %q", err, tc.reason)
			}
		})
	}
}
