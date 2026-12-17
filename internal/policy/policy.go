// Package policy decides whether a SQL statement is safe to run, without a database.
package policy

import (
	"errors"
	"fmt"
	"strings"

	pgquery "github.com/pganalyze/pg_query_go/v6"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Check returns nil when sql is a single read-only statement, or the reason it is rejected.
func Check(sql string) error {
	// The C parser stops at a NUL byte, so anything after it would go unchecked.
	if strings.ContainsRune(sql, 0) {
		return errors.New("SQL contains a NUL byte")
	}

	tree, err := pgquery.Parse(sql)
	if err != nil {
		return fmt.Errorf("invalid SQL: %w", err)
	}

	switch len(tree.Stmts) {
	case 0:
		return errors.New("no SQL statement found")
	case 1:
	default:
		return fmt.Errorf("only one statement is allowed, found %d", len(tree.Stmts))
	}

	stmt := tree.Stmts[0].Stmt
	if err := checkTree(stmt.ProtoReflect()); err != nil {
		return err
	}
	return checkStatementType(stmt)
}

func checkStatementType(stmt *pgquery.Node) error {
	if explain := stmt.GetExplainStmt(); explain != nil {
		stmt = explain.Query
		if stmt.GetSelectStmt() != nil {
			return nil
		}
	}
	// VALUES and TABLE are parsed as SelectStmt.
	if stmt.GetSelectStmt() != nil || stmt.GetVariableShowStmt() != nil {
		return nil
	}
	return errors.New("only SELECT, VALUES, TABLE, SHOW and EXPLAIN of a query are allowed")
}

// checkTree applies checkNode to a message and everything nested in it.
func checkTree(msg protoreflect.Message) error {
	if err := checkNode(msg.Interface()); err != nil {
		return err
	}

	var err error
	msg.Range(func(field protoreflect.FieldDescriptor, value protoreflect.Value) bool {
		if field.Message() == nil {
			return true
		}
		if !field.IsList() {
			err = checkTree(value.Message())
			return err == nil
		}
		for i := range value.List().Len() {
			if err = checkTree(value.List().Get(i).Message()); err != nil {
				return false
			}
		}
		return true
	})
	return err
}

func checkNode(node any) error {
	switch n := node.(type) {
	case *pgquery.InsertStmt:
		return errors.New("INSERT is not allowed")
	case *pgquery.UpdateStmt:
		return errors.New("UPDATE is not allowed")
	case *pgquery.DeleteStmt:
		return errors.New("DELETE is not allowed")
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
		for _, option := range n.Options {
			if option.GetDefElem().GetDefname() == "analyze" {
				return errors.New("EXPLAIN ANALYZE is not allowed because it executes the query")
			}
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
	}
	return nil
}
