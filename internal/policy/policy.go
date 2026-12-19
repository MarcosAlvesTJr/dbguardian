// Package policy decides whether a SQL statement is safe to run, without a database.
package policy

import (
	"errors"
	"fmt"
	"strings"

	pgquery "github.com/pganalyze/pg_query_go/v6"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Options loosen or tighten the rules of Check for a connection's level.
type Options struct {
	// AllowExplainAnalyze allows EXPLAIN ANALYZE of a query, which runs it.
	AllowExplainAnalyze bool
	// CatalogOnly limits tables and functions to pg_catalog and
	// information_schema, and denies the catalog views that hold table data.
	// Unqualified names are allowed: the query runs with search_path set to
	// pg_catalog.
	CatalogOnly bool
	// AllowDML allows INSERT, and UPDATE and DELETE with a WHERE, as the
	// statement itself.
	AllowDML bool
	// AllowDDL allows schema changes that run inside a transaction.
	AllowDDL bool
}

// Kind is the type of a checked statement.
type Kind int

const (
	// KindQuery is SELECT, VALUES or TABLE, which can run in a cursor.
	KindQuery Kind = iota
	KindShow
	KindExplain
	// KindWrite is INSERT, UPDATE or DELETE.
	KindWrite
	// KindDDL is a schema change.
	KindDDL
)

// Statement is a statement that passed the checks.
type Statement struct {
	// SQL is the deparsed statement: it is exactly what was checked, without
	// comments or anything after the statement.
	SQL  string
	Kind Kind
	// Query is the deparsed query that runs and must pass the cost check: the
	// statement itself, or the query of EXPLAIN ANALYZE. It is empty when
	// nothing runs, as with SHOW or a plain EXPLAIN.
	Query string
	// Removed are the tables a TRUNCATE or DROP TABLE removes the rows of.
	Removed []Table
}

// Table names a table as the statement wrote it; Schema is empty when the
// search path decides.
type Table struct {
	Schema string
	Name   string
}

// Check returns nil when sql is a single read-only statement, or the reason it is rejected.
func Check(sql string) error {
	_, err := Prepare(sql, Options{})
	return err
}

// Prepare checks sql with opts and returns the statement to run.
func Prepare(sql string, opts Options) (Statement, error) {
	// The C parser stops at a NUL byte, so anything after it would go unchecked.
	if strings.ContainsRune(sql, 0) {
		return Statement{}, errors.New("SQL contains a NUL byte")
	}

	tree, err := pgquery.Parse(sql)
	if err != nil {
		return Statement{}, fmt.Errorf("invalid SQL: %w", err)
	}

	switch len(tree.Stmts) {
	case 0:
		return Statement{}, errors.New("no SQL statement found")
	case 1:
	default:
		return Statement{}, fmt.Errorf("only one statement is allowed, found %d", len(tree.Stmts))
	}

	stmt := tree.Stmts[0].Stmt
	c := checker{opts: opts, top: stmt}
	if err := c.checkTree(stmt.ProtoReflect()); err != nil {
		return Statement{}, err
	}
	kind, err := c.statementKind(stmt)
	if err != nil {
		return Statement{}, err
	}
	deparsed, err := pgquery.Deparse(tree)
	if err != nil {
		return Statement{}, fmt.Errorf("cannot rebuild the statement: %w", err)
	}
	query, err := costQuery(tree, kind, deparsed)
	if err != nil {
		return Statement{}, err
	}
	return Statement{SQL: deparsed, Kind: kind, Query: query, Removed: removedTables(stmt)}, nil
}

func costQuery(tree *pgquery.ParseResult, kind Kind, deparsed string) (string, error) {
	switch kind {
	case KindQuery, KindWrite:
		return deparsed, nil
	case KindExplain:
		explain := tree.Stmts[0].Stmt.GetExplainStmt()
		if !hasAnalyze(explain) {
			return "", nil
		}
		query, err := pgquery.Deparse(&pgquery.ParseResult{Version: tree.Version, Stmts: []*pgquery.RawStmt{{Stmt: explain.Query}}})
		if err != nil {
			return "", fmt.Errorf("cannot rebuild the query of EXPLAIN ANALYZE: %w", err)
		}
		return query, nil
	}
	return "", nil
}

// hasAnalyze counts ANALYZE false too, so the query is checked whenever it might run.
func hasAnalyze(explain *pgquery.ExplainStmt) bool {
	for _, option := range explain.Options {
		if option.GetDefElem().GetDefname() == "analyze" {
			return true
		}
	}
	return false
}

func (c checker) statementKind(stmt *pgquery.Node) (Kind, error) {
	if explain := stmt.GetExplainStmt(); explain != nil {
		if explain.Query.GetSelectStmt() != nil {
			return KindExplain, nil
		}
	}
	// VALUES and TABLE are parsed as SelectStmt.
	if stmt.GetSelectStmt() != nil {
		return KindQuery, nil
	}
	if stmt.GetVariableShowStmt() != nil {
		return KindShow, nil
	}
	if c.opts.AllowDML && (stmt.GetInsertStmt() != nil || stmt.GetUpdateStmt() != nil || stmt.GetDeleteStmt() != nil) {
		return KindWrite, nil
	}
	if c.opts.AllowDDL {
		ok, err := checkDDL(stmt)
		if err != nil {
			return 0, err
		}
		if ok {
			return KindDDL, nil
		}
		return 0, errors.New("this statement is not allowed: use SELECT, SHOW, EXPLAIN, INSERT, UPDATE, DELETE, or CREATE, ALTER, DROP, TRUNCATE or COMMENT of tables, indexes, views, sequences, schemas and types")
	}
	if c.opts.AllowDML {
		return 0, errors.New("only SELECT, VALUES, TABLE, SHOW, EXPLAIN of a query, INSERT, UPDATE and DELETE are allowed")
	}
	return 0, errors.New("only SELECT, VALUES, TABLE, SHOW and EXPLAIN of a query are allowed")
}

type checker struct {
	opts Options
	top  *pgquery.Node
}

// checkTree applies checkNode to a message and everything nested in it.
func (c checker) checkTree(msg protoreflect.Message) error {
	if err := c.checkNode(msg.Interface()); err != nil {
		return err
	}

	var err error
	msg.Range(func(field protoreflect.FieldDescriptor, value protoreflect.Value) bool {
		if field.Message() == nil {
			return true
		}
		if !field.IsList() {
			err = c.checkTree(value.Message())
			return err == nil
		}
		for i := range value.List().Len() {
			if err = c.checkTree(value.List().Get(i).Message()); err != nil {
				return false
			}
		}
		return true
	})
	return err
}

func (c checker) checkNode(node any) error {
	switch n := node.(type) {
	case *pgquery.InsertStmt:
		return c.checkDML("INSERT", n == c.top.GetInsertStmt(), false, nil)
	case *pgquery.UpdateStmt:
		return c.checkDML("UPDATE", n == c.top.GetUpdateStmt(), true, n.WhereClause)
	case *pgquery.DeleteStmt:
		return c.checkDML("DELETE", n == c.top.GetDeleteStmt(), true, n.WhereClause)
	case *pgquery.MergeStmt:
		return errors.New("MERGE is not allowed")
	case *pgquery.SelectStmt:
		if n.IntoClause != nil {
			return errors.New("SELECT INTO is not allowed because it creates a table")
		}
		if len(n.LockingClause) > 0 {
			return errors.New("row locks (FOR UPDATE, FOR SHARE) are not allowed")
		}
	case *pgquery.ExplainStmt:
		if hasAnalyze(n) && !c.opts.AllowExplainAnalyze {
			return errors.New("EXPLAIN ANALYZE is not allowed because it executes the query")
		}
	case *pgquery.FuncCall:
		if len(n.Funcname) == 0 {
			return nil
		}
		// The last part is the function name; earlier parts are the schema.
		name := n.Funcname[len(n.Funcname)-1].GetString_().GetSval()
		if isUnsafeFunction(name) {
			return fmt.Errorf("function %s is not allowed", name)
		}
		if c.opts.CatalogOnly && len(n.Funcname) > 1 {
			schema := n.Funcname[len(n.Funcname)-2].GetString_().GetSval()
			if !catalogSchemas[schema] {
				return fmt.Errorf("function %s.%s is not allowed: only catalog functions are", schema, name)
			}
		}
	case *pgquery.RangeVar:
		if c.opts.CatalogOnly {
			return checkCatalogRelation(n)
		}
	}
	return nil
}

// checkDML allows a write only as the statement itself: a write inside a
// query, such as in a WITH, would run where the summary cannot describe it.
func (c checker) checkDML(verb string, top, needsWhere bool, where *pgquery.Node) error {
	if !c.opts.AllowDML {
		return fmt.Errorf("%s is not allowed", verb)
	}
	if !top {
		return fmt.Errorf("%s is only allowed as the statement itself, not inside another statement", verb)
	}
	if needsWhere && where == nil {
		return fmt.Errorf("%s needs a WHERE", verb)
	}
	return nil
}

var catalogSchemas = map[string]bool{"pg_catalog": true, "information_schema": true}

// Catalog relations that hold table contents: column statistics keep sample
// values, and pg_largeobject keeps large object data.
var dataCatalogs = map[string]bool{
	"pg_stats":              true,
	"pg_stats_ext":          true,
	"pg_stats_ext_exprs":    true,
	"pg_statistic":          true,
	"pg_statistic_ext_data": true,
	"pg_largeobject":        true,
}

func checkCatalogRelation(r *pgquery.RangeVar) error {
	if r.Catalogname != "" || (r.Schemaname != "" && !catalogSchemas[r.Schemaname]) {
		return fmt.Errorf("table %s is not allowed: only pg_catalog and information_schema are", qualifiedName(r))
	}
	if dataCatalogs[r.Relname] {
		return fmt.Errorf("%s is not allowed because it holds table data", r.Relname)
	}
	return nil
}

func qualifiedName(r *pgquery.RangeVar) string {
	parts := []string{}
	for _, part := range []string{r.Catalogname, r.Schemaname, r.Relname} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, ".")
}
