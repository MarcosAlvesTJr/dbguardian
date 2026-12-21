# dbguardian

dbguardian stops Claude Code from running destructive or very slow SQL against
your Postgres databases.

It does this in two ways:

- **`dbguardian query`** runs one SQL statement through a connection you
  stored. Each connection has a permission level (read only, writes, schema
  changes, ...) and limits (timeout, rows, estimated cost, changed rows).
  Writes are rolled back unless they are explicitly committed.
- **A Claude Code hook** checks every Bash command before it runs. It denies
  `psql` calls that are not read-only, and asks you before
  `dbguardian query --commit` applies a write.

Claude learns how to use it from a skill that dbguardian installs. Database
passwords stay in the macOS Keychain, behind Touch ID, where Claude cannot read
them.

dbguardian runs on macOS and works with PostgreSQL.

- [Install](#install)
- [Quick start](#quick-start)
- [How it works](#how-it-works)
- [Levels and limits](#levels-and-limits)
- [Commands](#commands)
- [Writes](#writes)
- [Exit codes](#exit-codes)
- [The Claude Code hook](#the-claude-code-hook)
- [The Claude Code skill](#the-claude-code-skill)
- [Files and environment variables](#files-and-environment-variables)
- [Security](#security)
- [Development](#development)

## Install

With Homebrew:

```sh
brew tap marcosalvestjr/tap
brew trust --formula marcosalvestjr/tap/dbguardian
brew install dbguardian
```

Homebrew does not load formulae from a third-party tap until you trust them,
so `brew trust` is needed once. The formula builds dbguardian from source, so
Homebrew installs Go as a build dependency.

With Go 1.26 or later:

```sh
go install github.com/MarcosAlvesTJr/dbguardian/cmd/dbguardian@latest
```

`go install` puts the binary in `$GOBIN`, or `$(go env GOPATH)/bin` when
`GOBIN` is not set. That folder must be on your `PATH`.

From a clone of this repository:

```sh
go install ./cmd/dbguardian
```

To upgrade, run the same command again (`brew upgrade dbguardian` with
Homebrew). After an upgrade, run `dbguardian skill install` again so Claude
gets the current instructions.

## Quick start

1. Connect Claude Code to dbguardian:

   ```sh
   dbguardian hook install
   dbguardian skill install
   ```

2. Add a connection in your own terminal. dbguardian asks for Touch ID, then
   for the database password:

   ```sh
   dbguardian connection add app-local \
     --database app --user app_readonly \
     --project ~/code/app --default
   ```

   ```text
   connected as app_readonly to PostgreSQL 17.2
   added connection app-local with level read
   ```

3. Run a query from the project folder:

   ```sh
   cd ~/code/app
   dbguardian query 'SELECT id, email FROM users ORDER BY id LIMIT 3'
   ```

   ```text
   id,email
   1,ana@example.com
   2,ben@example.com
   3,
   ```

From now on, when Claude needs the database in `~/code/app`, it runs
`dbguardian query` with the `app-local` connection.

## How it works

A connection is stored in two places:

- **The macOS Keychain** holds everything that controls what a query can do:
  host, port, database, role, password, SSL mode, level and limits. Changing
  any of it needs Touch ID, so Claude cannot change it.
- **The config file** (`~/.config/dbguardian/connections.toml`) holds what is
  safe for Claude to read: the description, environment, project folders and
  whether the connection is a project's default. Nothing in it can widen what
  a query may do.

When you run `dbguardian query`:

1. It picks the connection: the one named with `--db`, or the default
   connection of the project folder you are in.
2. It checks the statement against the connection's level, without contacting
   the database. Anything the level does not allow is rejected here.
3. It connects with the stored role and opens a transaction: read-only for
   reads, read-write for writes. It sets the statement timeout and the lock
   timeout for that transaction.
4. It asks Postgres for the statement's estimated cost (`EXPLAIN`) and rejects
   it when the cost is over the connection's limit.
5. It runs the statement and prints the rows as CSV, up to the row limit.
6. For a write, it counts the changed rows, then rolls back, or commits when
   `--commit` is given and the count is within the limit.

The database also enforces the role's own privileges, so use a role with only
the privileges the level needs. `connection add` checks the role against the
level (see [connection add](#connection-add)).

## Levels and limits

Each connection has one level. A level allows everything the levels above it
allow.

| Level     | Allows                                                                       |
| --------- | ---------------------------------------------------------------------------- |
| `schema`  | Queries on the system catalogs (`pg_catalog`, `information_schema`) only.    |
| `read`    | `SELECT`, `VALUES`, `TABLE`, `SHOW`, and `EXPLAIN` without `ANALYZE`.        |
| `analyze` | `EXPLAIN ANALYZE`, which runs the query to measure it.                       |
| `write`   | `INSERT`, and `UPDATE` and `DELETE` with a `WHERE`.                          |
| `ddl`     | Schema changes: `CREATE`, `ALTER`, `DROP`, `TRUNCATE`, `COMMENT` and renames. |

Each level has default limits. A connection can change them with the flags in
the last column.

| Limit                       | `schema` | `read`  | `analyze`  | `write`, `ddl` | Flag                 |
| --------------------------- | -------- | ------- | ---------- | -------------- | -------------------- |
| Statement timeout           | 5s       | 10s     | 60s        | 10s            | `--timeout`          |
| Rows printed                | 500      | 500     | 5,000      | 500            | `--max-rows`         |
| Estimated cost              | 100,000  | 100,000 | 10,000,000 | 100,000        | `--max-cost`         |
| Rows a committed write may change | –  | –       | –          | 100            | `--max-changed-rows` |

dbguardian also sets a lock timeout: how long a statement may wait for a row
or table that another session has locked before it fails.

- For reads, it is half the statement timeout (5s with the `read` defaults).
- For writes, it is also half the statement timeout, but never more than 2
  seconds.

Writes get the shorter wait because Postgres makes other sessions that need
the same table wait behind a write that is waiting for a lock. Failing after 2
seconds keeps a preview from holding up your application.

### What every level rejects

These are rejected whatever the level, because they cannot be checked or
rolled back:

- More than one statement in a call.
- `MERGE`, `COPY`, `SELECT ... INTO`, `SELECT ... FOR UPDATE` and other row
  locks.
- `SET`, `RESET`, `GRANT`, `REVOKE`, role changes, `DO` blocks, and
  `CREATE FUNCTION` or `CREATE PROCEDURE`.
- `VACUUM`, `ANALYZE`, `CLUSTER`, `REINDEX`, `LOCK`, `LISTEN` and `NOTIFY`.
- Anything with `CONCURRENTLY`, which cannot run inside a transaction.
- `TRUNCATE ... CASCADE`, `DROP SCHEMA ... CASCADE` and `DROP TYPE ... CASCADE`,
  which can remove tables the statement does not name.
- Functions that change server state, sleep, take advisory locks, read server
  files or run SQL given as text, such as `pg_sleep`, `pg_terminate_backend`,
  `set_config`, `nextval`, `pg_read_file`, `lo_import`, `dblink` and
  `query_to_xml`.
- At `schema`, catalog views that contain table data, such as `pg_stats` and
  `pg_statistic`, and functions outside `pg_catalog` and `information_schema`.
- At `write`, `INSERT`, `UPDATE` and `DELETE` inside a `WITH` or another
  statement.

## Commands

| Command                                                 | What it does                                            |
| ------------------------------------------------------- | ------------------------------------------------------- |
| [`query`](#query)                                       | Run a statement through a stored connection.            |
| [`check`](#check)                                       | Check a statement against the read-only rules, offline. |
| [`connection add`](#connection-add)                     | Add a connection.                                       |
| [`connection edit`](#connection-edit)                   | Change a connection.                                    |
| [`connection set-password`](#connection-set-password)   | Change a connection's password.                         |
| [`connection test`](#connection-test)                   | Connect and check the role.                             |
| [`connection list`](#connection-list)                   | List connections.                                       |
| [`connection remove`](#connection-remove)               | Remove a connection.                                    |
| [`hook`](#hook)                                         | The Claude Code hook itself.                            |
| [`hook install`](#hook-install)                         | Add the hook to Claude Code's settings.                 |
| [`skill install`](#skill-install)                       | Install the Claude Code skill.                          |

Every command accepts `-h` or `--help`.

### query

```text
dbguardian query [sql] [--db NAME] [--commit]
```

Runs one statement and prints its rows as CSV on stdout. Without a `sql`
argument, it reads the statement from stdin.

| Flag        | What it does                                                                                           |
| ----------- | ------------------------------------------------------------------------------------------------------ |
| `--db NAME` | Connection to use. Without it, the default connection of the current project is used.                  |
| `--commit`  | Applies a write instead of rolling it back, if it changes no more rows than the connection allows.     |

**Choosing the connection.** Without `--db`, dbguardian looks for the project
folder that contains the current directory; the deepest one wins. It uses that
project's default connection. A production connection is never a default, so
it must always be named with `--db`.

**Output.** The first line is the column names. `NULL` is an empty field and
an empty string is `""`, so the two can be told apart. Values that contain a
comma, a quote or a newline are quoted.

When there are more rows than the limit, or more than 1 MB of output, the
output stops and a note goes to stderr:

```text
dbguardian: output cut at 500 rows, the limit of this connection; add a LIMIT or a narrower WHERE
```

Examples:

```sh
# The project's default connection
dbguardian query 'SELECT count(*) FROM orders'

# Another connection
dbguardian query --db analytics-staging 'SELECT * FROM events WHERE id = 42'

# A longer statement from a heredoc
dbguardian query --db app-local <<'SQL'
SELECT u.id, u.email, count(o.id) AS orders
FROM users u
LEFT JOIN orders o ON o.user_id = u.id
WHERE u.created_at > now() - interval '7 days'
GROUP BY u.id, u.email
SQL

# The plan, without running the query
dbguardian query 'EXPLAIN SELECT * FROM orders WHERE customer_id = 7'

# A table's columns, at any level
dbguardian query "SELECT column_name, data_type FROM information_schema.columns WHERE table_name = 'orders'"
```

A statement the level does not allow is rejected before it reaches the
database. The message names the connection and level:

```text
$ dbguardian query 'DELETE FROM orders WHERE id = 1'
rejected: DELETE is not allowed (connection app-local, level read)
```

A statement over the cost limit is rejected with the most expensive steps of
its plan:

```text
$ dbguardian query 'SELECT * FROM orders o JOIN order_items i ON i.order_id = o.id'
rejected: estimated cost 1,284,113 is over the limit of 100,000 (connection app-local, level read)
Most expensive steps, by the cost of the step alone:
  Seq Scan on public.order_items, cost 912,400, 40,000,000 rows
  Hash Join, cost 301,220, 40,000,000 rows
  Seq Scan on public.orders, cost 70,493, 200,000 rows
Add a WHERE on an indexed column, a LIMIT, or fewer joins.
```

For writes, see [Writes](#writes).

### check

```text
dbguardian check [sql]
```

Checks a statement against the read-only rules without a connection or a
database. Without a `sql` argument, it reads stdin. It prints `allowed` and
exits 0, or prints the reason and exits 1. These are the same rules the hook
applies to `psql`.

```text
$ dbguardian check 'SELECT * FROM users WHERE id = 1'
allowed

$ dbguardian check 'DELETE FROM users WHERE id = 1'
rejected: DELETE is not allowed

$ dbguardian check 'SELECT pg_sleep(10)'
rejected: function pg_sleep is not allowed
```

### connection add

```text
dbguardian connection add <name> [flags]
```

Adds a connection. It asks for Touch ID, then for the password in the
terminal, connects with that role, checks it against the level, and saves the
connection. It must run in a terminal: Claude Code cannot run it.

| Flag                     | Default     | What it does                                                                                  |
| ------------------------ | ----------- | --------------------------------------------------------------------------------------------- |
| `--host`                 | `localhost` | Database host.                                                                                |
| `--port`                 | `5432`      | Database port.                                                                                |
| `--database`             |             | Database name.                                                                                |
| `--user`                 |             | Database role.                                                                                |
| `--sslmode`              | `prefer`    | `disable`, `allow`, `prefer`, `require`, `verify-ca` or `verify-full`.                        |
| `--level`                | `read`      | `schema`, `read`, `analyze`, `write` or `ddl`.                                                |
| `--env`                  | `local`     | `local`, `staging` or `production`.                                                           |
| `--description`          |             | What the database is. Shown in `connection list`, so Claude can pick the right connection.    |
| `--project DIR`          |             | Project folder that uses this connection. Repeat it for several folders.                      |
| `--default`              | `false`     | Use this connection in its projects when a query has no `--db`.                               |
| `--timeout`              | level's     | Statement timeout, such as `30s` or `2m`.                                                     |
| `--max-rows`             | level's     | Rows printed before the output is cut.                                                        |
| `--max-cost`             | level's     | Highest estimated cost a statement may have. Accepts `1e7`.                                   |
| `--max-changed-rows`     | level's     | Rows a committed write may change.                                                            |

A limit set to `0` uses the level's default.

**Role check.** Before it saves, dbguardian connects and inspects the role:

- At `schema`, `read` and `analyze`, a superuser is refused. A role that can
  change data or schema is accepted with a warning: dbguardian blocks the
  writes, but anything else that uses the role is not limited.
- At `write`, a role that cannot write to any table is refused. At `ddl`, a
  role that cannot create objects is refused too. A superuser is accepted with
  a warning.

**Rules for defaults.** A project has at most one default connection, a
default needs at least one `--project`, and a production connection cannot be
a default.

Examples:

```sh
# Read-only, the default for one project
dbguardian connection add app-local \
  --database app --user app_readonly \
  --project ~/code/app --default \
  --description "App database in Docker"

# Staging, writes allowed, smaller limits
dbguardian connection add app-staging \
  --host staging-db.internal --sslmode verify-full \
  --database app --user app_writer \
  --env staging --level write --max-changed-rows 20 \
  --project ~/code/app

# Production, catalog only, always named with --db
dbguardian connection add app-prod \
  --host prod-db.internal --sslmode verify-full \
  --database app --user app_readonly \
  --env production --level schema
```

```text
connected as app_writer to PostgreSQL 17.2
added connection app-staging with level write
```

### connection edit

```text
dbguardian connection edit <name> [flags]
```

Changes a connection. It asks for Touch ID. It takes the same flags as
`connection add`, except `--project`, and changes only the flags you pass.

| Flag                   | What it does                                  |
| ---------------------- | --------------------------------------------- |
| `--add-project DIR`    | Adds a project folder. Repeatable.            |
| `--remove-project DIR` | Removes a project folder. Repeatable.         |
| `--default=false`      | Stops the connection being a project default. |

When `--user` or `--host` changes, it asks for the password in the terminal,
because the stored password belongs to the old role or server.

When the host, port, database, role, SSL mode or level changes, it connects
again and repeats the role check before saving. If the connection fails,
nothing is saved.

```sh
dbguardian connection edit app-staging --max-changed-rows 50
dbguardian connection edit app-local --level analyze --timeout 30s
dbguardian connection edit app-local --add-project ~/code/app-admin
```

### connection set-password

```text
dbguardian connection set-password <name>
```

Asks for Touch ID, then for the new password, and replaces the stored one.
Use it after the role's password changes on the server.

### connection test

```text
dbguardian connection test <name>
```

Connects with the stored settings and repeats the role check, without
changing anything. It does not ask for Touch ID.

```text
$ dbguardian connection test app-local
connected as app_readonly to PostgreSQL 17.2
connection app-local works with level read
```

### connection list

```text
dbguardian connection list
```

Lists the connections from the config file. It does not read the Keychain or
ask for Touch ID, so Claude can run it. A `*` marks the connections of the
project folder you are in.

```text
$ dbguardian connection list
   NAME         LEVEL   ENV         DEFAULT  DESCRIPTION              PROJECTS
*  app-local    read    local       yes      App database in Docker   /Users/me/code/app
*  app-staging  write   staging              Staging                  /Users/me/code/app
   app-prod     schema  production           Production
```

### connection remove

```text
dbguardian connection remove <name>
```

Asks for Touch ID, then removes the connection from the Keychain and the
config file.

### hook

```text
dbguardian hook
```

The command Claude Code runs before each tool call. It reads Claude Code's
hook input on stdin and prints its decision as JSON on stdout. You do not run
it yourself; [`hook install`](#hook-install) sets it up. See
[The Claude Code hook](#the-claude-code-hook).

### hook install

```text
dbguardian hook install [--settings FILE] [--dry-run]
```

Adds a `PreToolUse` hook for Bash to Claude Code's `settings.json` that runs
this binary by its absolute path.

| Flag              | What it does                                                                  |
| ----------------- | ----------------------------------------------------------------------------- |
| `--settings FILE` | Settings file to change. Default: `~/.claude/settings.json`.                  |
| `--dry-run`       | Prints the new file instead of writing it.                                    |

- Every other setting and hook is kept, in the same order.
- Running it again changes nothing. If the binary moved, it updates the path
  of the existing hook instead of adding a second one.
- The previous file is copied to `settings.json.bak` before it changes.
- A file that is not valid JSON is left as it is, and the command exits 3.
- For a Homebrew install, it records `/opt/homebrew/bin/dbguardian`, which
  stays valid across upgrades.

```text
$ dbguardian hook install
added the hook to /Users/me/.claude/settings.json
the previous file is in /Users/me/.claude/settings.json.bak
```

The hook it adds:

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [{ "type": "command", "command": "/opt/homebrew/bin/dbguardian hook" }]
      }
    ]
  }
}
```

### skill install

```text
dbguardian skill install [--dir DIR]
```

Writes the skill to `~/.claude/skills/dbguardian/SKILL.md`, replacing an
older copy. The skill is part of the binary, so this works without the
repository.

| Flag        | What it does                                                         |
| ----------- | -------------------------------------------------------------------- |
| `--dir DIR` | Folder to write `SKILL.md` into. Default: `~/.claude/skills/dbguardian`. |

```text
$ dbguardian skill install
installed the skill in /Users/me/.claude/skills/dbguardian/SKILL.md
```

## Writes

A connection at `write` or `ddl` can change data. Every write runs inside a
transaction that is **rolled back** unless you pass `--commit`.

1. Run the write without `--commit`. This is a preview: it shows what the
   statement would change, then rolls it back.

   ```text
   $ dbguardian query --db app-staging 'DELETE FROM accounts WHERE id = 3'
   dbguardian: rolled back; DELETE would change 11 rows: public.accounts 1 deleted, public.entries 10 deleted. Pass --commit to apply it.
   ```

2. Run it again with `--commit` to apply it:

   ```text
   $ dbguardian query --db app-staging --commit 'DELETE FROM accounts WHERE id = 3'
   dbguardian: committed; DELETE changed 11 rows: public.accounts 1 deleted, public.entries 10 deleted.
   ```

**Counting changed rows.** dbguardian counts the rows inserted, updated and
deleted in every table, including rows changed by `ON DELETE CASCADE` and by
triggers. `TRUNCATE` and `DROP TABLE` count the rows of the tables they
remove, using the table statistics (shown as "about"). A table that was never
analyzed is counted exactly.

**The changed-row limit.** With `--commit`, a write that changes more rows
than the connection's `--max-changed-rows` is rolled back and rejected with
exit code 1. The preview says so in advance:

```text
$ dbguardian query --db app-staging 'DELETE FROM accounts WHERE id IN (4, 5)'
dbguardian: rolled back; DELETE would change 22 rows: public.accounts 2 deleted, public.entries 20 deleted. That is over the limit of 20 rows, so --commit would be rejected.

$ dbguardian query --db app-staging --commit 'DELETE FROM accounts WHERE id IN (4, 5)'
rejected: DELETE would change 22 rows, over the limit of 20; nothing was changed (connection app-staging, level write)
public.accounts 2 deleted, public.entries 20 deleted
```

**`RETURNING`** rows are printed as CSV, like a query:

```text
$ dbguardian query --db app-staging "INSERT INTO accounts VALUES (100, 'new', 5) RETURNING id, owner"
id,owner
100,new
dbguardian: rolled back; INSERT would change 1 row: public.accounts 1 inserted. Pass --commit to apply it.
```

**Schema changes** at `ddl` follow the same flow:

```text
$ dbguardian query --db app-local-ddl 'CREATE TABLE audit_log (id bigint PRIMARY KEY, body text)'
dbguardian: rolled back; CREATE TABLE would change no rows. Pass --commit to apply it.

$ dbguardian query --db app-local-ddl --commit 'TRUNCATE big_table'
rejected: TRUNCATE TABLE would change about 1,000 rows, over the limit of 100; nothing was changed (connection app-local-ddl, level ddl)
public.big_table about 1,000 removed
```

**What a preview leaves behind.** A preview really runs the statement before
it rolls back, so some effects remain:

- Sequences advance, so later inserts skip the ids the preview used.
- The rows it touches stay locked while it runs.
- Triggers that act outside the database (sending a message, calling a URL)
  still run.

Writes go through the cost check like queries, and an `UPDATE` or `DELETE`
without a `WHERE` is always rejected.

## Exit codes

| Code | Meaning                                                                                                    |
| ---- | ---------------------------------------------------------------------------------------------------------- |
| 0    | Done.                                                                                                      |
| 1    | Rejected: by the level, the cost limit, the changed-row limit, a refused Touch ID, or `check`.             |
| 2    | Mistake in the command: unknown flag, missing argument, unknown connection, or no connection chosen.       |
| 3    | Failure: the database (connection, permission, SQL error, timeout), the Keychain, or a file.              |

Errors go to stderr. Database errors include the SQLSTATE:

```text
$ dbguardian query --db app-staging --commit "UPDATE notes SET body = 'x' WHERE id = 1"
SQL error 42501: permission denied for table notes
```

## The Claude Code hook

[`hook install`](#hook-install) makes Claude Code run `dbguardian hook` before
every Bash command. The hook looks inside the command, including through
`sudo`, `env`, `timeout`, `docker exec`, `docker compose exec`, `bash -c`,
heredoc scripts, `eval` and `rtk`, and decides:

- **Deny** a `psql` call that is not read-only. The SQL must pass the same
  rules as [`check`](#check), whether it comes from `-c`, `-f`, a heredoc, a
  here-string or a file redirect. These are denied too:
  - interactive `psql`, and SQL from a pipe or a variable;
  - options that write files (`-o`, `-L`), substitute variables (`-v`,
    `--set`) or are interactive (`-s`);
  - meta-commands other than `\d...`, `\l`, `\conninfo`, `\echo`, `\qecho`,
    `\x`, `\timing`, `\g`, `\gx` and some `\pset` options;
  - `psql` passed to a command the hook cannot follow, such as `nohup`,
    `xargs`, `ssh` or `kubectl exec`.
- **Deny** a command when its Bash command name, a command name in a supported
  wrapper, or a shell script comes from an expansion, even if the Bash text
  does not contain `psql`. For example,
  `P=ps; ${P}ql -c "DROP TABLE t"` is denied because the hook cannot determine
  what will run. Variables in ordinary commands' data arguments are unaffected;
  SQL passed to `psql` still needs to be literal.
- **Ask** you before `dbguardian query --commit` runs. It also asks when it
  cannot tell whether a literal `dbguardian` call commits, for example when an
  argument comes from a variable.
- **Allow** other inspected commands, without a decision, so Claude Code's own
  permission rules apply.

When it denies, Claude sees the reason:

```text
dbguardian: psql -c: DELETE is not allowed
```

Any failure in the hook, including input it cannot read, denies the command.

## The Claude Code skill

[`skill install`](#skill-install) writes a skill that tells Claude to:

- use `dbguardian query` for every database access instead of `psql`;
- run `dbguardian connection list` to find the right connection;
- read the CSV output and the exit codes, and narrow a query that was cut;
- use the steps listed in a cost rejection to add an indexed `WHERE` or a
  `LIMIT`;
- preview every write, show you the summary, and use `--commit` only after
  you agree;
- never work around a rejection with another statement or `psql`;
- never run the `connection` commands that need Touch ID, and never ask for a
  password: it tells you the command to run instead.

The skill is in [`skill/SKILL.md`](skill/SKILL.md).

## Files and environment variables

| Path                                     | What it holds                                                    |
| ---------------------------------------- | ---------------------------------------------------------------- |
| Keychain, service `dbguardian`           | One item per connection: settings, password, level and limits.   |
| `~/.config/dbguardian/connections.toml`  | Descriptions, environments, project folders and defaults.        |
| `~/.claude/settings.json`                | Claude Code settings, where `hook install` adds the hook.        |
| `~/.claude/skills/dbguardian/SKILL.md`   | The skill.                                                       |

The config file looks like this. Edit it with the `connection` commands rather
than by hand.

```toml
[connections.app-local]
description = "App database in Docker"
environment = "local"
level = "read"
projects = ["/Users/me/code/app"]
default = true

[connections.app-prod]
environment = "production"
level = "schema"
```

The `level` in this file is only a copy for `connection list`. Queries use the
level stored in the Keychain.

| Variable            | Effect                                                                    |
| ------------------- | ------------------------------------------------------------------------- |
| `DBGUARDIAN_CONFIG` | Path of the config file.                                                  |
| `XDG_CONFIG_HOME`   | Folder of the config file when `DBGUARDIAN_CONFIG` is not set.            |
| `CLAUDE_CONFIG_DIR` | Claude Code's folder, used by `hook install` and `skill install`.         |

## Security

- **Hook scope:** the hook inspects Bash text and supported wrappers. Other
  database clients and shell scripts run from files fall outside this check.
  Database role privileges still determine what those commands can do.
- **Use a role with only the privileges the level needs**: `SELECT` for
  `read`, plus `INSERT`, `UPDATE` and `DELETE` on specific tables for `write`.
  dbguardian checks each statement, but the role is the last line of defense.
- **Production:** give production connections the `schema` or `read` level,
  with a read-only role. They are never used without `--db`.
- **Keychain dialogs:** deny any macOS dialog that asks for the `dbguardian`
  Keychain items on behalf of a program other than `dbguardian`.
- **After an upgrade**, macOS asks once whether the new binary may read its
  Keychain items, because macOS sees each build as a new program. Choose
  "Always Allow". Signing every build with the same certificate avoids the
  question.
- **What a preview leaves behind:** see [Writes](#writes).

## Development

```sh
go test ./...      # unit tests
./e2e/run.sh       # end-to-end tests against the binary and a Postgres container (needs Docker)
```

[`e2e/README.md`](e2e/README.md) describes the end-to-end tests and the checks
that need a person, such as Touch ID.

## License

[MIT](LICENSE)
