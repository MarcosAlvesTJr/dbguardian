## Code comments

- Do not write comments by default. Use clear names and small functions instead.
- Comment only what the code cannot show: the behavior of an external service, a workaround for a library or platform bug (with a link), a business or legal rule, or a hidden constraint.
- Doc comments on exported names are allowed, because `go doc` publishes them.
- Never restate the code, label a section, describe your change or keep old code.
- When you change code, update or delete the comments about it. Keep the ones that explain a reason.
- Good: `// Claude Code runs the command when the hook exits with an error, so a denial is reported on stdout with exit code 0.` Bad: `// stdinScript returns the SQL that psql reads from standard input.`
