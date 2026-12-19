package policy

import (
	"errors"
	"fmt"

	pgquery "github.com/pganalyze/pg_query_go/v6"
)

var ddlObjects = map[pgquery.ObjectType]bool{
	pgquery.ObjectType_OBJECT_TABLE:         true,
	pgquery.ObjectType_OBJECT_INDEX:         true,
	pgquery.ObjectType_OBJECT_VIEW:          true,
	pgquery.ObjectType_OBJECT_MATVIEW:       true,
	pgquery.ObjectType_OBJECT_SEQUENCE:      true,
	pgquery.ObjectType_OBJECT_TYPE:          true,
	pgquery.ObjectType_OBJECT_SCHEMA:        true,
	pgquery.ObjectType_OBJECT_COLUMN:        true,
	pgquery.ObjectType_OBJECT_TABCONSTRAINT: true,
	pgquery.ObjectType_OBJECT_ATTRIBUTE:     true,
}

// checkDDL reports whether stmt is a schema change the ddl level allows. The
// statement must run inside the transaction, so that a preview can roll it back.
func checkDDL(stmt *pgquery.Node) (bool, error) {
	switch {
	case stmt.GetCreateStmt() != nil, stmt.GetViewStmt() != nil, stmt.GetAlterTableStmt() != nil,
		stmt.GetCreateSeqStmt() != nil, stmt.GetAlterSeqStmt() != nil, stmt.GetCompositeTypeStmt() != nil,
		stmt.GetCreateEnumStmt() != nil, stmt.GetAlterEnumStmt() != nil, stmt.GetCommentStmt() != nil:
		return true, nil
	case stmt.GetCreateTableAsStmt() != nil:
		if stmt.GetCreateTableAsStmt().Query.GetSelectStmt() == nil {
			return false, errors.New("CREATE TABLE AS is only allowed with a query")
		}
		return true, nil
	case stmt.GetCreateSchemaStmt() != nil:
		if len(stmt.GetCreateSchemaStmt().SchemaElts) > 0 {
			return false, errors.New("CREATE SCHEMA is only allowed on its own: create its objects in separate statements")
		}
		return true, nil
	case stmt.GetIndexStmt() != nil:
		if stmt.GetIndexStmt().Concurrent {
			return false, errors.New("CREATE INDEX CONCURRENTLY cannot run inside a transaction, so it cannot be rolled back")
		}
		return true, nil
	case stmt.GetRenameStmt() != nil:
		return ddlObjects[stmt.GetRenameStmt().RenameType], nil
	case stmt.GetAlterObjectSchemaStmt() != nil:
		return ddlObjects[stmt.GetAlterObjectSchemaStmt().ObjectType], nil
	case stmt.GetDropStmt() != nil:
		return checkDrop(stmt.GetDropStmt())
	case stmt.GetTruncateStmt() != nil:
		if stmt.GetTruncateStmt().Behavior == pgquery.DropBehavior_DROP_CASCADE {
			return false, errors.New("TRUNCATE CASCADE is not allowed: it empties tables that the statement does not name")
		}
		return true, nil
	}
	return false, nil
}

func checkDrop(drop *pgquery.DropStmt) (bool, error) {
	if !ddlObjects[drop.RemoveType] {
		return false, nil
	}
	if drop.Concurrent {
		return false, errors.New("DROP INDEX CONCURRENTLY cannot run inside a transaction, so it cannot be rolled back")
	}
	cascade := drop.Behavior == pgquery.DropBehavior_DROP_CASCADE
	if cascade && (drop.RemoveType == pgquery.ObjectType_OBJECT_SCHEMA || drop.RemoveType == pgquery.ObjectType_OBJECT_TYPE) {
		return false, fmt.Errorf("DROP %s CASCADE is not allowed: it can remove tables or columns that the statement does not name",
			map[pgquery.ObjectType]string{pgquery.ObjectType_OBJECT_SCHEMA: "SCHEMA", pgquery.ObjectType_OBJECT_TYPE: "TYPE"}[drop.RemoveType])
	}
	return true, nil
}

func removedTables(stmt *pgquery.Node) []Table {
	var tables []Table
	if truncate := stmt.GetTruncateStmt(); truncate != nil {
		for _, rel := range truncate.Relations {
			if rv := rel.GetRangeVar(); rv != nil {
				tables = append(tables, Table{Schema: rv.Schemaname, Name: rv.Relname})
			}
		}
	}
	if drop := stmt.GetDropStmt(); drop != nil && drop.RemoveType == pgquery.ObjectType_OBJECT_TABLE {
		for _, object := range drop.Objects {
			var parts []string
			for _, item := range object.GetList().GetItems() {
				parts = append(parts, item.GetString_().GetSval())
			}
			switch len(parts) {
			case 1:
				tables = append(tables, Table{Name: parts[0]})
			case 2, 3:
				tables = append(tables, Table{Schema: parts[len(parts)-2], Name: parts[len(parts)-1]})
			}
		}
	}
	return tables
}
