package policy

import (
	"strings"
	"testing"
)

func TestPrepareKindAndDeparse(t *testing.T) {
	cases := []struct {
		name, sql, want string
		kind            Kind
	}{
		{"select", "select id from orders -- trailing comment", "SELECT id FROM orders", KindQuery},
		{"semicolon", "SELECT 1;", "SELECT 1", KindQuery},
		{"values", "VALUES (1)", "VALUES (1)", KindQuery},
		{"table", "TABLE orders", "SELECT * FROM orders", KindQuery},
		{"show", "SHOW work_mem", "SHOW work_mem", KindShow},
		{"explain", "EXPLAIN SELECT 1", "EXPLAIN SELECT 1", KindExplain},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stmt, err := Prepare(tc.sql, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if stmt.SQL != tc.want || stmt.Kind != tc.kind {
				t.Errorf("Prepare(%q) = %q kind %d, want %q kind %d", tc.sql, stmt.SQL, stmt.Kind, tc.want, tc.kind)
			}
		})
	}
}

func TestPrepareCostQuery(t *testing.T) {
	opts := Options{AllowExplainAnalyze: true}
	cases := map[string]string{
		"select id from orders; -- c":             "SELECT id FROM orders",
		"EXPLAIN SELECT * FROM orders":            "",
		"EXPLAIN ANALYZE SELECT * FROM orders":    "SELECT * FROM orders",
		"EXPLAIN (ANALYZE false) SELECT 1":        "SELECT 1",
		"EXPLAIN (BUFFERS, ANALYZE) TABLE orders": "SELECT * FROM orders",
		"SHOW work_mem":                           "",
	}
	for sql, want := range cases {
		stmt, err := Prepare(sql, opts)
		if err != nil {
			t.Fatalf("Prepare(%q) = %v", sql, err)
		}
		if stmt.Query != want {
			t.Errorf("Prepare(%q).Query = %q, want %q", sql, stmt.Query, want)
		}
	}
}

func TestPrepareExplainAnalyze(t *testing.T) {
	for _, sql := range []string{"EXPLAIN ANALYZE SELECT * FROM orders", "EXPLAIN (ANALYZE, BUFFERS) SELECT 1"} {
		if _, err := Prepare(sql, Options{}); err == nil || !strings.Contains(err.Error(), "EXPLAIN ANALYZE") {
			t.Errorf("Prepare(%q) without the option = %v, want rejected", sql, err)
		}
		stmt, err := Prepare(sql, Options{AllowExplainAnalyze: true})
		if err != nil || stmt.Kind != KindExplain {
			t.Errorf("Prepare(%q) with the option = %+v, %v", sql, stmt, err)
		}
	}
	if _, err := Prepare("EXPLAIN ANALYZE DELETE FROM orders", Options{AllowExplainAnalyze: true}); err == nil {
		t.Error("EXPLAIN ANALYZE of a DELETE was allowed")
	}
}

func TestPrepareCatalogOnly(t *testing.T) {
	opts := Options{CatalogOnly: true}
	allowed := []string{
		"SELECT table_name, column_name, data_type FROM information_schema.columns WHERE table_name = 'orders'",
		"SELECT relname FROM pg_class",
		"SELECT * FROM pg_catalog.pg_indexes",
		"SELECT pg_get_indexdef(indexrelid) FROM pg_index",
		"SELECT pg_catalog.format_type(atttypid, atttypmod) FROM pg_attribute",
		"WITH t AS (SELECT relname FROM pg_class) SELECT * FROM t",
		"SHOW search_path",
		"SELECT 1",
	}
	for _, sql := range allowed {
		if _, err := Prepare(sql, opts); err != nil {
			t.Errorf("Prepare(%q) = %v, want allowed", sql, err)
		}
	}
	rejected := []struct{ sql, reason string }{
		{"SELECT * FROM public.orders", "table public.orders is not allowed"},
		{"SELECT * FROM app.public.orders", "table app.public.orders is not allowed"},
		{"SELECT * FROM pg_stats", "holds table data"},
		{"SELECT * FROM pg_catalog.pg_stats", "holds table data"},
		{"SELECT most_common_vals FROM pg_stats_ext", "holds table data"},
		{"SELECT public.leak()", "function public.leak is not allowed"},
		{"SELECT 1 FROM pg_class WHERE EXISTS (SELECT 1 FROM public.orders)", "public.orders"},
	}
	for _, tc := range rejected {
		_, err := Prepare(tc.sql, opts)
		if err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("Prepare(%q) = %v, want %q", tc.sql, err, tc.reason)
		}
	}
	if _, err := Prepare("SELECT * FROM public.orders", Options{}); err != nil {
		t.Errorf("without CatalogOnly, public.orders = %v", err)
	}
}
