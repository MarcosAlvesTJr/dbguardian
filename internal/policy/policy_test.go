package policy

import (
	"strings"
	"testing"
)

func TestCheckAllows(t *testing.T) {
	cases := map[string]string{
		"select":                       "SELECT id, name FROM users WHERE id = 1",
		"trailing semicolon":           "SELECT 1;",
		"values":                       "VALUES (1), (2)",
		"table":                        "TABLE users",
		"show":                         "SHOW statement_timeout",
		"read CTE":                     "WITH u AS (SELECT * FROM users) SELECT * FROM u",
		"union":                        "SELECT 1 UNION ALL SELECT 2",
		"safe functions":               "SELECT count(*), lower(name), now() FROM users GROUP BY name",
		"explain":                      "EXPLAIN SELECT * FROM users",
		"explain with options":         "EXPLAIN (FORMAT JSON, VERBOSE) SELECT * FROM users",
		"write keyword in string":      "SELECT 'DELETE FROM users; DROP TABLE users'",
		"write keyword in comment":     "SELECT 1 -- ; DROP TABLE users",
		"write keyword in identifier":  `SELECT "delete" FROM "update"`,
		"unsafe function name as text": "SELECT 'pg_sleep(10)'",
		"unsafe function as column":    "SELECT nextval FROM counters",
	}
	for name, sql := range cases {
		t.Run(name, func(t *testing.T) {
			if err := Check(sql); err != nil {
				t.Errorf("Check(%q) = %v, want allowed", sql, err)
			}
		})
	}
}

func TestCheckRejects(t *testing.T) {
	cases := []struct{ name, sql, reason string }{
		{"empty", "", "no SQL statement"},
		{"only comment", "-- nothing", "no SQL statement"},
		{"invalid", "SELEC 1", "invalid SQL"},
		{"NUL byte", "SELECT 1\x00; DROP TABLE users", "NUL"},
		{"multiple reads", "SELECT 1; SELECT 2", "one statement"},
		{"read then write", "SELECT 1; DROP TABLE users", "one statement"},

		{"insert", "INSERT INTO users VALUES (1)", "INSERT"},
		{"update", "UPDATE users SET name = 'a' WHERE id = 1", "UPDATE"},
		{"delete", "DELETE FROM users WHERE id = 1", "DELETE"},
		{"merge", "MERGE INTO a USING b ON a.id = b.id WHEN MATCHED THEN DELETE", "MERGE"},
		{"comment inside keyword sequence", "DELETE /* x */ FROM users", "DELETE"},
		{"truncate", "TRUNCATE users", "only"},
		{"drop", "DROP TABLE users", "only"},
		{"create", "CREATE TABLE t (id int)", "only"},
		{"create table as", "CREATE TABLE t AS SELECT 1", "only"},
		{"alter", "ALTER TABLE users ADD COLUMN a int", "only"},
		{"grant", "GRANT ALL ON users TO public", "only"},
		{"copy to program", "COPY (SELECT 1) TO PROGRAM 'sh'", "only"},
		{"do block", "DO $$ BEGIN DELETE FROM users; END $$", "only"},
		{"call", "CALL cleanup()", "only"},
		{"set", "SET statement_timeout = 0", "only"},
		{"begin", "BEGIN", "only"},
		{"prepare", "PREPARE p AS SELECT 1", "only"},
		{"execute", "EXECUTE p", "only"},
		{"vacuum", "VACUUM users", "only"},
		{"refresh", "REFRESH MATERIALIZED VIEW v", "only"},

		{"delete in CTE", "WITH d AS (DELETE FROM users RETURNING *) SELECT * FROM d", "DELETE"},
		{"update in nested CTE", "SELECT * FROM (WITH u AS (UPDATE users SET a = 1 RETURNING *) SELECT * FROM u) s", "UPDATE"},
		{"select into", "SELECT * INTO copy FROM users", "SELECT INTO"},
		{"select into in union", "SELECT 1 INTO t UNION SELECT 2", "SELECT INTO"},
		{"for update", "SELECT * FROM users FOR UPDATE", "row locks"},
		{"for share in subquery", "SELECT * FROM (SELECT * FROM users FOR SHARE) s", "row locks"},

		{"explain analyze", "EXPLAIN ANALYZE SELECT 1", "EXPLAIN ANALYZE"},
		{"explain analyze option", "EXPLAIN (VERBOSE, ANALYZE true) SELECT 1", "EXPLAIN ANALYZE"},
		{"explain write", "EXPLAIN DELETE FROM users", "DELETE"},
		{"explain create table as", "EXPLAIN CREATE TABLE t AS SELECT 1", "only"},

		{"terminate backend", "SELECT pg_terminate_backend(1)", "pg_terminate_backend"},
		{"schema-qualified", "SELECT pg_catalog.pg_sleep(10)", "pg_sleep"},
		{"upper case", "SELECT PG_SLEEP(10)", "pg_sleep"},
		{"quoted", `SELECT "pg_sleep"(10)`, "pg_sleep"},
		{"in where", "SELECT 1 FROM users WHERE pg_sleep(1) IS NULL", "pg_sleep"},
		{"in from", "SELECT * FROM dblink('c', 'DELETE FROM users') AS t(a int)", "dblink"},
		{"in explain", "EXPLAIN SELECT pg_sleep(1)", "pg_sleep"},
		{"set_config", "SELECT set_config('statement_timeout', '0', false)", "set_config"},
		{"nextval", "SELECT nextval('users_id_seq')", "nextval"},
		{"setval", "SELECT setval('users_id_seq', 1)", "setval"},
		{"advisory lock", "SELECT pg_advisory_lock(1)", "pg_advisory_lock"},
		{"try advisory lock", "SELECT pg_try_advisory_xact_lock(1)", "pg_try_advisory_xact_lock"},
		{"large object", "SELECT lo_unlink(1)", "lo_unlink"},
		{"file read", "SELECT pg_read_file('/etc/passwd')", "pg_read_file"},
		{"SQL passed as text", "SELECT query_to_xml('SELECT * FROM users', true, true, '')", "query_to_xml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Check(tc.sql)
			if err == nil {
				t.Fatalf("Check(%q) allowed, want rejected", tc.sql)
			}
			if !strings.Contains(err.Error(), tc.reason) {
				t.Errorf("Check(%q) = %q, want reason containing %q", tc.sql, err, tc.reason)
			}
		})
	}
}
