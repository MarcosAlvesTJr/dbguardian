# dbguardian

dbguardian stops Claude Code from running destructive or very slow SQL. It has
two parts:

- A Claude Code hook that checks every Bash command. It denies `psql` calls
  that are not read-only, and asks you before `dbguardian query --commit`
  applies a write.
- `dbguardian query`, which runs one statement through a connection you
  stored, with a permission level and limits per connection.

## Setup

```sh
go install ./cmd/dbguardian
dbguardian hook install
dbguardian skill install
```

- `hook install` adds the hook to `~/.claude/settings.json`, next to your
  other hooks, and keeps the previous file in `settings.json.bak`.
  `--dry-run` prints the change instead.
- `skill install` writes `~/.claude/skills/dbguardian/SKILL.md`, which tells
  Claude how to use `dbguardian query`. Run it again after an upgrade.

Then add connections in your own terminal. Claude cannot run these commands:
they need a terminal and Touch ID.

```sh
dbguardian connection add app-local --database app --user app_readonly \
  --project ~/code/app --default
dbguardian connection list
```

## Flags

`-h, --help` works on every command. `check`, `hook`, `connection
set-password`, `connection remove`, `connection list` and `connection test`
take no flags.

| Command                             | Flag                   | What it does                                                                                                    |
| ----------------------------------- | ---------------------- | --------------------------------------------------------------------------------------------------------------- |
| `query`                             | `--db NAME`            | Connection to use. Without it, the project's default connection is used (never a production one).               |
| `query`                             | `--commit`             | Applies a write instead of rolling it back, if it is within the changed-row limit. The hook asks you first.     |
| `connection add`, `connection edit` | `--host`               | Database host (default `localhost`).                                                                            |
|                                     | `--port`               | Database port (default `5432`).                                                                                 |
|                                     | `--database`           | Database name.                                                                                                  |
|                                     | `--user`               | Database role.                                                                                                  |
|                                     | `--sslmode`            | `disable`, `allow`, `prefer`, `require`, `verify-ca` or `verify-full` (default `prefer`).                       |
|                                     | `--level`              | `schema`, `read`, `analyze`, `write` or `ddl` (default `read`).                                                 |
|                                     | `--env`                | `local`, `staging` or `production` (default `local`). A production connection is never used as the default.     |
|                                     | `--description`        | What the database is, shown in `connection list`.                                                               |
|                                     | `--default`            | Makes this the connection `query` uses in its projects when there is no `--db`. `--default=false` removes it.   |
|                                     | `--timeout`            | Statement timeout, for example `30s`. `0` uses the level default.                                               |
|                                     | `--max-rows`           | Rows a query returns before the output is cut. `0` uses the level default.                                      |
|                                     | `--max-changed-rows`   | Rows a write may change before `--commit` is rejected. `0` uses the level default.                              |
|                                     | `--max-cost`           | Highest planner cost estimate a query may have. `0` uses the level default.                                     |
| `connection add`                    | `--project DIR`        | Project folder that uses this connection. Repeatable.                                                           |
| `connection edit`                   | `--add-project DIR`    | Adds a project folder. Repeatable.                                                                              |
| `connection edit`                   | `--remove-project DIR` | Removes a project folder. Repeatable.                                                                           |
| `hook install`                      | `--settings FILE`      | Settings file to change (default: Claude Code's user `settings.json`).                                          |
| `hook install`                      | `--dry-run`            | Prints the new file instead of writing it.                                                                      |
| `skill install`                     | `--dir DIR`            | Folder to write `SKILL.md` into (default `~/.claude/skills/dbguardian`).                                        |

The defaults apply to `connection add`. `connection edit` changes only the
flags you pass and keeps the rest of the connection.

## Levels

Each connection has a level. A level allows everything the levels above it
allow.

| Level     | Allows                                                      | Timeout | Rows | Changed rows | Cost |
| --------- | ----------------------------------------------------------- | ------- | ---- | ------------ | ---- |
| `schema`  | catalog queries only                                        | 5s      | 500  | –            | 100k |
| `read`    | `SELECT`, `SHOW`, `EXPLAIN`                                 | 10s     | 500  | –            | 100k |
| `analyze` | `EXPLAIN ANALYZE`                                           | 60s     | 5000 | –            | 10M  |
| `write`   | `INSERT`, `UPDATE` and `DELETE` with a `WHERE`              | 10s     | 500  | 100          | 100k |
| `ddl`     | `CREATE`, `ALTER`, `DROP`, `TRUNCATE` of tables and similar | 10s     | 500  | 100          | 100k |

A write is rolled back unless `--commit` is given, and with `--commit` it is
rolled back too when it changes more rows than the limit. Rows changed by
cascades and triggers count, and `TRUNCATE` and `DROP TABLE` count the rows of
the tables they remove.

A preview runs the statement and then rolls it back, so some effects remain:
sequences advance, the rows it touches stay locked while it runs, and
triggers that act outside the database still run.

## Keychain

Connection settings and passwords are stored in the macOS Keychain.

- Deny any macOS dialog that asks for the `dbguardian` Keychain items on
  behalf of a program other than `dbguardian`.
- After you rebuild or upgrade `dbguardian`, macOS asks once whether the new
  binary may read its items. Choose "Always Allow".

## Tests

```sh
go test ./...
./e2e/run.sh
```

`e2e/README.md` describes the end-to-end tests and the checks that need a
person.
