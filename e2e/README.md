# End-to-end tests

```sh
./e2e/run.sh
```

It prints one line per case, the `#` comments in the scripts, and the full log
of a failing script. Arguments go to `go test`, such as
`./e2e/run.sh -run TestPostgres/roles`. The same tests run with
`DBGUARDIAN_E2E=1 go test ./e2e/`.

Without `DBGUARDIAN_E2E=1` the tests are skipped. They build `dbguardian` with
the `e2e` tag and run the scripts in
`testdata/` against it. `testdata/postgres` starts a Postgres container from
`testdata/init.sql`, so it needs Docker.

The `e2e` build replaces the parts that need a person with environment
variables:

- `DBGUARDIAN_E2E_STORE`: a JSON file instead of the Keychain.
- `DBGUARDIAN_E2E_AUTH=deny`: Touch ID refused; otherwise it passes.
- `DBGUARDIAN_E2E_PASSWORD`: the password instead of the terminal prompt.

Never install a binary built with the `e2e` tag.

## Keychain

```sh
DBGUARDIAN_KEYCHAIN_TEST=1 go test -run TestKeychainStore ./internal/connection/
```

It writes, overwrites and deletes items of the service `dbguardian-test` in the
login keychain.

## Manual checks

Touch ID and the password prompt need a person. Run these with a binary built
without the tag, in a terminal:

1. `dbguardian connection add <name> ...`: Touch ID appears; approving it asks
   for the password; the connection is saved.
2. The same command, canceling Touch ID: exit code 1, nothing is saved.
3. `dbguardian connection add` run by Claude Code: exit code 3, no terminal.
4. Rebuild the binary, then `dbguardian connection test <name>`: macOS asks
   for the Keychain password once; denying it gives exit code 3.
