package connection

import "fmt"

// Role describes the database role a connection logs in with.
type Role struct {
	Name          string
	Superuser     bool
	CanWrite      bool
	CanCreate     bool
	ServerVersion string
}

// CheckRole compares a role with the level of a connection. An error means the
// connection must not be saved; warnings are reported but allowed.
func CheckRole(level Level, role Role) (warnings []string, err error) {
	if !level.Writes() {
		if role.Superuser {
			return nil, fmt.Errorf("role %s is a superuser; use a role with only SELECT privileges for level %s", role.Name, level)
		}
		if role.CanWrite || role.CanCreate {
			warnings = append(warnings, fmt.Sprintf("role %s can change data or schema; dbguardian blocks it, but anything else using this role is not limited", role.Name))
		}
		return warnings, nil
	}

	if role.Superuser {
		warnings = append(warnings, fmt.Sprintf("role %s is a superuser", role.Name))
		return warnings, nil
	}
	if !role.CanWrite {
		return nil, fmt.Errorf("role %s cannot write to any table, so level %s would always fail", role.Name, level)
	}
	if level == LevelDDL && !role.CanCreate {
		return nil, fmt.Errorf("role %s cannot create objects, so level ddl would always fail", role.Name)
	}
	return warnings, nil
}
