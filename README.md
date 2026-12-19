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

`connection add` and `connection edit` change the limits with `--timeout`,
`--max-rows`, `--max-changed-rows` and `--max-cost`.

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
