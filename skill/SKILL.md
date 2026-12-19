---
name: dbguardian
description: Query or change a Postgres database through dbguardian, which checks every statement against the connection's permission level and limits. Use it whenever you need to read data, inspect a schema, check a query plan, or insert, update or delete rows in a Postgres database, instead of psql or any other client.
---

<!-- Installed by `dbguardian skill install`; the next install replaces changes made here. -->

# dbguardian

dbguardian runs one SQL statement through a connection the user stored, and refuses what the connection's level does not allow. Use it for every database access. Do not run `psql` or other clients directly: a hook denies unsafe `psql` calls, and dbguardian connections are the only ones you have credentials for.

## Pick a connection

```sh
dbguardian connection list
```

It lists the connection names, their level (`schema`, `read`, `analyze`, `write`, `ddl`) and environment. A `*` marks the connections mapped to the current folder. `dbguardian query` uses the project's default connection; pass `--db NAME` to use another one. A production connection is never a default: name it with `--db`, and only when the user asked for production.

## Run a query

```sh
dbguardian query 'SELECT id, email FROM users WHERE id = 42'
dbguardian query --db analytics-staging 'SELECT count(*) FROM events'
dbguardian query --db app-local <<'SQL'
SELECT column_name, data_type FROM information_schema.columns WHERE table_name = 'users'
SQL
```

- One statement per call.
- The result is CSV with a header row on stdout. An empty field is `NULL`; `""` is an empty string.
- A note on stderr starting with `dbguardian: output cut` means there were more rows or more than 1 MB. Narrow the query with a `WHERE`, fewer columns or a `LIMIT`; do not run it again unchanged.

## Exit codes

- `0`: done.
- `1`: rejected by the connection's level or limits. The reason says why. Do not work around it with another statement, by splitting the query, or with `psql`. Change the query to fit, or tell the user what was blocked and why; only the user can change a connection's level or limits.
- `2`: no connection chosen, or a mistake in the command. The message lists the connections; pass `--db`.
- `3`: a database, connection or timeout error. `SQL error` messages include the SQLSTATE.

## Cost limit

Before a query runs, dbguardian asks Postgres for its estimated cost. Over the connection's limit, it is rejected with the most expensive steps of the plan, such as `Seq Scan on public.orders`. Add a `WHERE` on an indexed column, a `LIMIT`, or remove joins; `EXPLAIN` without `ANALYZE` shows the plan without running the query.

## Writes

Only `write` connections run `INSERT`, `UPDATE` and `DELETE` (which need a `WHERE`), and only `ddl` connections run schema changes such as `CREATE TABLE`, `ALTER TABLE`, `DROP TABLE` and `TRUNCATE`.

A write is rolled back unless you pass `--commit`. Always:

1. Run the statement without `--commit`. stderr says what it would change, for example `rolled back; DELETE would change 11 rows: public.accounts 1 deleted, public.entries 10 deleted.` Rows changed by cascades and triggers are counted.
2. Show the user that summary and ask whether to apply it.
3. Only after the user agrees, run the same statement with `--commit`. Claude Code asks the user to confirm it.

A write over the connection's changed-row limit is rejected with `--commit`, and the preview says so. Do not split it into smaller writes to get under the limit unless the user asks you to.

A preview really runs the statement and then rolls it back, so some effects remain: sequences advance and leave gaps, the rows it touches stay locked while it runs, and triggers that act outside the database still run. Mention this before previewing a write on a shared or production database.

## Connections are the user's

Never run `dbguardian connection add`, `edit`, `set-password` or `remove`: they need the user at a terminal and Touch ID. When a connection is missing or its level is too low, tell the user the command to run in their own terminal, for example:

```sh
dbguardian connection add app-local --database app --user app_readonly --project ~/code/app --default
```

Never ask the user for a database password.
