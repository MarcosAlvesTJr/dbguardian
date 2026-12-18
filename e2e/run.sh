#!/bin/sh
# Runs the end-to-end tests and prints one line per case: each "#" comment in a
# script starts a case, which passed if the script went on past it. A failing
# script also gets its full log.
set -u
cd "$(dirname "$0")/.."
log=$(mktemp)
trap 'rm -f "$log"' EXIT

DBGUARDIAN_E2E=1 go test -count=1 -v ./e2e/ "$@" >"$log" 2>&1
status=$?

awk '
function show(line) {
	if (script != shown) { print script; shown = script }
	print line
}
function flush(mark) {
	if (pending != "") show("    " mark " " pending)
	pending = ""
}
function endblock() {
	flush("✓")
	if (blockfailed) failures = failures "\n" block
	block = ""
	blockfailed = 0
	started = 0
}
/^=== (NAME|CONT)  Test[A-Za-z]+\// {
	endblock()
	script = $0
	sub(/^=== [A-Z]+  /, "", script)
	block = script
	next
}
/^(=== |--- |ok |FAIL)/ { endblock() }
/^        [#>]/ { started = 1 }
/^        / && started { block = block "\n" $0 }
/^        # .* \([0-9.]+s\)$/ {
	flush("✓")
	pending = $0
	sub(/^        # /, "", pending)
	sub(/ \([0-9.]+s\)$/, "", pending)
	next
}
/^        FAIL: testdata\// {
	line = $0
	sub(/^        FAIL: /, "", line)
	flush("✗")
	show("      " line)
	blockfailed = 1
	next
}
/^(ok|FAIL)[ \t]/ { summary = $0 }
/cannot (build|start)/ { setup = setup "\n" $0 }
END {
	endblock()
	if (setup != "") print setup
	if (summary != "") print "\n" summary
	if (failures != "") print "\nlogs of the failing scripts:" failures
}
' "$log"

exit "$status"
