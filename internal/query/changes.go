package query

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MarcosAlvesTJr/dbguardian/internal/policy"
)

// TableChange counts the rows a write changed in one table.
type TableChange struct {
	Table                      string
	Inserted, Updated, Deleted int64
	// Removed counts the rows of a table that TRUNCATE or DROP TABLE removes.
	Removed int64
	// Estimated means Removed comes from the planner statistics.
	Estimated bool
}

func (c TableChange) total() int64 { return c.Inserted + c.Updated + c.Deleted + c.Removed }

func (c TableChange) describe() string {
	var parts []string
	if c.Removed > 0 {
		about := ""
		if c.Estimated {
			about = "about "
		}
		parts = append(parts, about+formatNumber(float64(c.Removed))+" removed")
	}
	for _, p := range []struct {
		n    int64
		verb string
	}{{c.Inserted, "inserted"}, {c.Updated, "updated"}, {c.Deleted, "deleted"}} {
		if p.n > 0 {
			parts = append(parts, formatNumber(float64(p.n))+" "+p.verb)
		}
	}
	return c.Table + " " + strings.Join(parts, ", ")
}

// WriteResult describes what a write changed, or would change.
type WriteResult struct {
	// Command is the statement's command, such as UPDATE or CREATE TABLE.
	Command   string
	Changes   []TableChange
	Limit     int
	Committed bool
}

// Total counts the changed rows in every table, including rows changed by
// triggers and ON DELETE CASCADE.
func (w WriteResult) Total() int64 {
	var total int64
	for _, c := range w.Changes {
		total += c.total()
	}
	return total
}

// Summary describes the outcome for the person or agent that ran the write.
func (w WriteResult) Summary() string {
	var b strings.Builder
	if w.Committed {
		fmt.Fprintf(&b, "committed; %s changed %s", w.Command, w.rows())
	} else {
		fmt.Fprintf(&b, "rolled back; %s would change %s", w.Command, w.rows())
	}
	if details := w.details(); details != "" {
		b.WriteString(": " + details)
	}
	b.WriteString(".")
	switch {
	case w.Committed:
	case w.Total() > int64(w.Limit):
		fmt.Fprintf(&b, " That is over the limit of %s rows, so --commit would be rejected.", formatNumber(float64(w.Limit)))
	default:
		b.WriteString(" Pass --commit to apply it.")
	}
	return b.String()
}

func (w WriteResult) rows() string {
	total := w.Total()
	about := ""
	if slices.ContainsFunc(w.Changes, func(c TableChange) bool { return c.Estimated }) {
		about = "about "
	}
	switch total {
	case 0:
		return "no rows"
	case 1:
		return about + "1 row"
	}
	return about + formatNumber(float64(total)) + " rows"
}

func (w WriteResult) details() string {
	var parts []string
	for _, c := range w.Changes {
		if c.total() > 0 {
			parts = append(parts, c.describe())
		}
	}
	return strings.Join(parts, ", ")
}

// ChangeLimitError means a write with --commit changes more rows than the
// connection allows. It was rolled back.
type ChangeLimitError struct {
	Write WriteResult
}

func (e *ChangeLimitError) Error() string {
	msg := fmt.Sprintf("%s would change %s, over the limit of %s; nothing was changed",
		e.Write.Command, e.Write.rows(), formatNumber(float64(e.Write.Limit)))
	if details := e.Write.details(); details != "" {
		msg += "\n" + details
	}
	return msg
}

// readChanges reads the rows changed in the transaction so far, per table.
// pg_stat_xact_user_tables counts every insert, update and delete, including
// those of triggers and ON DELETE CASCADE, which the command tag leaves out.
// It does not count TRUNCATE or DROP TABLE.
func readChanges(ctx context.Context, tx pgx.Tx) ([]TableChange, error) {
	rows, err := tx.Query(ctx, `
		SELECT format('%I.%I', schemaname, relname), n_tup_ins, n_tup_upd, n_tup_del
		FROM pg_stat_xact_user_tables
		WHERE n_tup_ins + n_tup_upd + n_tup_del > 0`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (TableChange, error) {
		var c TableChange
		err := row.Scan(&c.Table, &c.Inserted, &c.Updated, &c.Deleted)
		return c, err
	})
}

// removedQuery returns the estimated rows of a table, adding up the
// partitions of a partitioned table, and whether any of them was never
// analyzed, which leaves reltuples at -1.
const removedQuery = `
SELECT format('%I.%I', n.nspname, target.relname),
	coalesce(sum(greatest(c.reltuples, 0)), 0)::bigint,
	coalesce(bool_or(c.reltuples < 0), false)
FROM pg_class target
JOIN pg_namespace n ON n.oid = target.relnamespace
JOIN pg_class c ON (c.oid = target.oid AND c.relkind <> 'p')
	OR c.oid IN (SELECT relid FROM pg_partition_tree(target.oid) WHERE isleaf)
WHERE target.oid = to_regclass($1)
GROUP BY n.nspname, target.relname`

// countRemoved counts the rows of the tables a TRUNCATE or DROP TABLE
// removes, before the statement runs. A table that was never analyzed is
// counted with count(*).
func countRemoved(ctx context.Context, tx pgx.Tx, tables []policy.Table) ([]TableChange, error) {
	var changes []TableChange
	for _, table := range tables {
		name := pgx.Identifier{table.Name}
		if table.Schema != "" {
			name = pgx.Identifier{table.Schema, table.Name}
		}
		c := TableChange{Estimated: true}
		var unknown bool
		err := tx.QueryRow(ctx, removedQuery, name.Sanitize()).Scan(&c.Table, &c.Removed, &unknown)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if unknown {
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+c.Table).Scan(&c.Removed); err != nil {
				return nil, err
			}
			c.Estimated = false
		}
		changes = append(changes, c)
	}
	return changes, nil
}

func mergeChanges(changed, removed []TableChange) []TableChange {
	all := append(changed, removed...)
	slices.SortStableFunc(all, func(a, b TableChange) int { return strings.Compare(a.Table, b.Table) })
	return all
}

// commandName drops the row counts from a command tag, such as "UPDATE 2".
// CREATE TABLE AS reports itself as SELECT.
func commandName(tag pgconn.CommandTag) string {
	name := strings.TrimRightFunc(tag.String(), func(r rune) bool { return unicode.IsDigit(r) || r == ' ' })
	if name == "SELECT" {
		return "CREATE TABLE AS"
	}
	return name
}
