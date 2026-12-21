package hook

import (
	"errors"

	"github.com/MarcosAlvesTJr/dbguardian/internal/psql"
	"github.com/MarcosAlvesTJr/dbguardian/internal/shell"
)

// psqlRule denies psql calls whose SQL or options are unsafe, whatever level
// any dbguardian connection has.
func psqlRule(command, cwd string) Decision {
	calls, err := shell.Find(command, "psql")
	if err != nil {
		if errors.Is(err, shell.ErrUnresolvedExecution) {
			return deny("this command may run psql (" + err.Error() + ")")
		}
		return deny(err.Error())
	}
	for _, call := range calls {
		if err := psql.Check(call, cwd); err != nil {
			return deny(err.Error())
		}
	}
	return Decision{}
}
