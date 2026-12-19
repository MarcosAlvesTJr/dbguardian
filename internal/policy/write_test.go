package policy

import (
	"slices"
	"strings"
	"testing"
)

var (
	writeOpts = Options{AllowExplainAnalyze: true, AllowDML: true}
	ddlOpts   = Options{AllowExplainAnalyze: true, AllowDML: true, AllowDDL: true}
)

func TestPrepareWrites(t *testing.T) {
	cases := []struct {
		sql   string
		opts  Options
		kind  Kind
		query bool
	}{
		{"INSERT INTO accounts VALUES (1, 'a', 0)", writeOpts, KindWrite, true},
		{"INSERT INTO accounts SELECT * FROM old_accounts ON CONFLICT (id) DO UPDATE SET owner = excluded.owner", writeOpts, KindWrite, true},
		{"UPDATE accounts SET balance = 0 WHERE id = 1 RETURNING id", writeOpts, KindWrite, true},
		{"DELETE FROM accounts USING entries WHERE entries.account_id = accounts.id", writeOpts, KindWrite, true},
		{"SELECT 1", writeOpts, KindQuery, true},
		{"CREATE TABLE t (id int PRIMARY KEY)", ddlOpts, KindDDL, false},
		{"CREATE TABLE t AS SELECT * FROM orders", ddlOpts, KindDDL, false},
		{"CREATE INDEX ON orders (customer_id)", ddlOpts, KindDDL, false},
		{"CREATE VIEW v AS SELECT id FROM orders", ddlOpts, KindDDL, false},
		{"ALTER TABLE orders ADD COLUMN note text", ddlOpts, KindDDL, false},
		{"ALTER TABLE orders RENAME COLUMN note TO memo", ddlOpts, KindDDL, false},
		{"CREATE SCHEMA reporting", ddlOpts, KindDDL, false},
		{"CREATE TYPE mood AS ENUM ('ok', 'sad')", ddlOpts, KindDDL, false},
		{"COMMENT ON TABLE orders IS 'orders'", ddlOpts, KindDDL, false},
		{"DROP INDEX orders_customer_idx", ddlOpts, KindDDL, false},
		{"DROP TABLE orders CASCADE", ddlOpts, KindDDL, false},
		{"TRUNCATE orders", ddlOpts, KindDDL, false},
	}
	for _, tc := range cases {
		stmt, err := Prepare(tc.sql, tc.opts)
		if err != nil {
			t.Errorf("Prepare(%q) = %v, want allowed", tc.sql, err)
			continue
		}
		if stmt.Kind != tc.kind || (stmt.Query != "") != tc.query {
			t.Errorf("Prepare(%q) = kind %d, query %q; want kind %d, cost check %v", tc.sql, stmt.Kind, stmt.Query, tc.kind, tc.query)
		}
	}
}

func TestPrepareRejectsWrites(t *testing.T) {
	cases := []struct {
		sql    string
		opts   Options
		reason string
	}{
		{"UPDATE accounts SET balance = 0 WHERE id = 1", Options{}, "UPDATE is not allowed"},
		{"UPDATE accounts SET balance = 0", writeOpts, "UPDATE needs a WHERE"},
		{"DELETE FROM entries", writeOpts, "DELETE needs a WHERE"},
		{"WITH d AS (DELETE FROM entries WHERE id = 1 RETURNING *) SELECT * FROM d", writeOpts, "only allowed as the statement itself"},
		{"INSERT INTO log WITH d AS (DELETE FROM entries WHERE id = 1 RETURNING *) SELECT * FROM d", writeOpts, "only allowed as the statement itself"},
		{"MERGE INTO accounts USING src ON accounts.id = src.id WHEN MATCHED THEN DELETE", writeOpts, "MERGE is not allowed"},
		{"UPDATE accounts SET id = nextval('s') WHERE id = 1", writeOpts, "function nextval is not allowed"},
		{"DROP TABLE entries", writeOpts, "INSERT, UPDATE and DELETE are allowed"},
		{"GRANT SELECT ON orders TO dbg_ro", ddlOpts, "this statement is not allowed"},
		{"CREATE ROLE x", ddlOpts, "this statement is not allowed"},
		{"CREATE FUNCTION f() RETURNS int AS 'SELECT 1' LANGUAGE sql", ddlOpts, "this statement is not allowed"},
		{"DO 'BEGIN END'", ddlOpts, "this statement is not allowed"},
		{"SET statement_timeout = 0", ddlOpts, "this statement is not allowed"},
		{"COPY orders TO STDOUT", ddlOpts, "this statement is not allowed"},
		{"VACUUM orders", ddlOpts, "this statement is not allowed"},
		{"LOCK TABLE orders", ddlOpts, "this statement is not allowed"},
		{"CREATE INDEX CONCURRENTLY ON orders (total)", ddlOpts, "CONCURRENTLY cannot run inside a transaction"},
		{"DROP INDEX CONCURRENTLY orders_total_idx", ddlOpts, "CONCURRENTLY cannot run inside a transaction"},
		{"DROP SCHEMA public CASCADE", ddlOpts, "DROP SCHEMA CASCADE is not allowed"},
		{"DROP TYPE mood CASCADE", ddlOpts, "DROP TYPE CASCADE is not allowed"},
		{"TRUNCATE accounts CASCADE", ddlOpts, "TRUNCATE CASCADE is not allowed"},
		{"CREATE SCHEMA s CREATE TABLE t (id int)", ddlOpts, "CREATE SCHEMA is only allowed on its own"},
		{"DROP ROLE dbg_ro", ddlOpts, "this statement is not allowed"},
		{"ALTER ROLE dbg_ro RENAME TO x", ddlOpts, "this statement is not allowed"},
	}
	for _, tc := range cases {
		_, err := Prepare(tc.sql, tc.opts)
		if err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("Prepare(%q) = %v, want %q", tc.sql, err, tc.reason)
		}
	}
}

func TestPrepareRemovedTables(t *testing.T) {
	cases := map[string][]Table{
		"TRUNCATE a, public.b":                 {{Name: "a"}, {Schema: "public", Name: "b"}},
		"DROP TABLE IF EXISTS a, app.public.b": {{Name: "a"}, {Schema: "public", Name: "b"}},
		"DROP VIEW v":                          nil,
		"DELETE FROM a WHERE id = 1":           nil,
	}
	for sql, want := range cases {
		stmt, err := Prepare(sql, ddlOpts)
		if err != nil {
			t.Fatalf("Prepare(%q) = %v", sql, err)
		}
		if !slices.Equal(stmt.Removed, want) {
			t.Errorf("Prepare(%q).Removed = %v, want %v", sql, stmt.Removed, want)
		}
	}
}
