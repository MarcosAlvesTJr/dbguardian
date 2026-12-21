// Package query runs a checked statement through a stored connection.
package query

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
	"github.com/MarcosAlvesTJr/dbguardian/internal/policy"
)

const (
	maxOutputBytes = 1 << 20
	cursorName     = "dbguardian_cursor"
	// clientMargin is how long the client waits past the statement timeout,
	// including the connection, before it cancels the query itself.
	clientMargin = 5 * time.Second
	// maxWriteLockWait is short because a statement waiting for a lock blocks
	// every later statement that needs a lock on the same table.
	maxWriteLockWait = 2 * time.Second
)

// Result reports emitted rows and, for a write, the transaction's changes.
type Result struct {
	Rows int
	// Cut says why the output stopped before the last row, or is empty.
	Cut string
	// Write describes the changes of a write statement, or is nil.
	Write *WriteResult
}

// PolicyOptions returns the checks for a level.
func PolicyOptions(level connection.Level) policy.Options {
	return policy.Options{
		AllowExplainAnalyze: level == connection.LevelAnalyze || level.Writes(),
		CatalogOnly:         level == connection.LevelSchema,
		AllowDML:            level.Writes(),
		AllowDDL:            level == connection.LevelDDL,
	}
}

// Run runs stmt in a transaction and writes its rows to out as CSV with a
// header row. Reads run read-only and are always rolled back. Writes are
// rolled back unless commit is set and they change no more rows than the
// connection allows; over the limit, Run returns a *ChangeLimitError. It
// returns a *CostError, without running anything, when the planner estimates
// the query costs more than the connection allows.
func Run(ctx context.Context, s connection.Settings, stmt policy.Statement, commit bool, out io.Writer) (Result, error) {
	writes := stmt.Kind == policy.KindWrite || stmt.Kind == policy.KindDDL
	if writes && !s.Level.Writes() {
		return Result{}, fmt.Errorf("level %s does not allow changes", s.Level)
	}
	limits := s.EffectiveLimits()
	lockWait := limits.Timeout / 2
	if writes {
		lockWait = min(lockWait, maxWriteLockWait)
	}
	fail := func(err error) error { return describe(err, s.Level, limits, lockWait) }

	ctx, cancel := context.WithTimeout(ctx, limits.Timeout+clientMargin)
	defer cancel()

	conn, err := pgx.Connect(ctx, s.URL())
	if err != nil {
		return Result{}, fmt.Errorf("cannot connect to %s:%d/%s: %w", s.Host, s.Port, s.Database, err)
	}
	defer conn.Close(context.Background())

	mode := pgx.ReadOnly
	if writes {
		mode = pgx.ReadWrite
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: mode})
	if err != nil {
		return Result{}, fail(err)
	}
	defer tx.Rollback(context.Background())

	if err := configure(ctx, tx, s.Level, limits, lockWait); err != nil {
		return Result{}, fail(err)
	}
	if stmt.Query != "" {
		if err := checkCost(ctx, tx, stmt.Query, limits.MaxCost); err != nil {
			if _, ok := errors.AsType[*CostError](err); ok {
				return Result{}, err
			}
			return Result{}, fail(err)
		}
	}
	var removed []TableChange
	if writes {
		if removed, err = countRemoved(ctx, tx, stmt.Removed); err != nil {
			return Result{}, fail(err)
		}
	}

	sql := stmt.SQL
	if stmt.Kind == policy.KindQuery {
		if _, err := tx.Exec(ctx, "DECLARE "+cursorName+" NO SCROLL CURSOR FOR "+stmt.SQL); err != nil {
			return Result{}, fail(err)
		}
		sql = fmt.Sprintf("FETCH FORWARD %d FROM %s", limits.MaxRows+1, cursorName)
	}

	buffered := bufio.NewWriter(out)
	result, tag, err := write(ctx, conn.PgConn(), sql, &csvWriter{out: buffered, max: maxOutputBytes}, limits.MaxRows)
	if flushErr := buffered.Flush(); err == nil {
		err = flushErr
	}
	if err != nil {
		return result, fail(err)
	}
	if !writes {
		return result, nil
	}

	changed, err := readChanges(ctx, tx)
	if err != nil {
		return result, fail(err)
	}
	w := &WriteResult{Command: commandName(tag), Changes: mergeChanges(changed, removed), Limit: limits.MaxChangedRows}
	result.Write = w
	if !commit {
		return result, nil
	}
	if w.Total() > int64(w.Limit) {
		return result, &ChangeLimitError{Write: *w}
	}
	if err := tx.Commit(ctx); err != nil {
		return result, fail(err)
	}
	w.Committed = true
	return result, nil
}

func configure(ctx context.Context, tx pgx.Tx, level connection.Level, limits connection.Limits, lockWait time.Duration) error {
	settings := [][2]string{
		{"statement_timeout", milliseconds(limits.Timeout)},
		{"lock_timeout", milliseconds(lockWait)},
		{"idle_in_transaction_session_timeout", milliseconds(limits.Timeout + clientMargin)},
		// The parser that checked the statement reads backslashes in strings as
		// plain characters; with this off, Postgres would read them as escapes.
		{"standard_conforming_strings", "on"},
	}
	if level == connection.LevelSchema {
		// pg_temp is searched first unless it is listed.
		settings = append(settings, [2]string{"search_path", "pg_catalog, pg_temp"})
	}
	for _, setting := range settings {
		if _, err := tx.Exec(ctx, "SELECT set_config($1, $2, true)", setting[0], setting[1]); err != nil {
			return err
		}
	}
	return nil
}

// write reads the result in text format, which is how Postgres prints every
// type, and stops writing after maxRows rows or when the output is full. The
// statement still runs to the end, so a write changes all its rows.
func write(ctx context.Context, conn *pgconn.PgConn, sql string, w *csvWriter, maxRows int) (Result, pgconn.CommandTag, error) {
	rr := conn.ExecParams(ctx, sql, nil, nil, nil, []int16{pgx.TextFormatCode})
	var result Result

	fields := rr.FieldDescriptions()
	header := make([][]byte, len(fields))
	for i, f := range fields {
		header[i] = []byte(f.Name)
	}
	if len(fields) > 0 {
		if err := w.writeRow(header); err != nil {
			rr.Close()
			return result, pgconn.CommandTag{}, err
		}
	}

	for rr.NextRow() {
		if result.Cut != "" {
			continue
		}
		if result.Rows == maxRows {
			result.Cut = fmt.Sprintf("output cut at %d rows, the limit of this connection; add a LIMIT or a narrower WHERE", maxRows)
			continue
		}
		if err := w.writeRow(rr.Values()); err != nil {
			if !errors.Is(err, errOutputFull) {
				rr.Close()
				return result, pgconn.CommandTag{}, err
			}
			result.Cut = fmt.Sprintf("output cut at 1 MB after %d rows; select fewer columns or rows", result.Rows)
			continue
		}
		result.Rows++
	}
	tag, err := rr.Close()
	return result, tag, err
}

func describe(err error, level connection.Level, limits connection.Limits, lockWait time.Duration) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pgErr.Code {
		case "57014":
			return fmt.Errorf("canceled after %s: the statement timeout of level %s", limits.Timeout, level)
		case "55P03":
			return fmt.Errorf("canceled after %s waiting for a lock held by another session", lockWait)
		}
		msg := fmt.Sprintf("SQL error %s: %s", pgErr.Code, pgErr.Message)
		if pgErr.Hint != "" {
			msg += " (hint: " + pgErr.Hint + ")"
		}
		return errors.New(msg)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("canceled after %s: the database did not answer", limits.Timeout+clientMargin)
	}
	return err
}

func milliseconds(d time.Duration) string {
	return fmt.Sprintf("%dms", d.Milliseconds())
}
