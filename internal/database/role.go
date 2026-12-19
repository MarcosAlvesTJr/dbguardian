// Package database runs statements against Postgres.
package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/MarcosAlvesTJr/dbguardian/internal/connection"
)

// CanWrite counts INSERT, UPDATE, DELETE or TRUNCATE on any table outside the
// system schemas. CanCreate counts creating schemas in the database or objects
// in any non-system schema; before Postgres 15 every role can create in public.
const roleQuery = `
SELECT
	current_user,
	r.rolsuper,
	current_setting('server_version'),
	EXISTS (
		SELECT 1
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p', 'v', 'm', 'f')
			AND n.nspname NOT IN ('pg_catalog', 'information_schema')
			AND n.nspname NOT LIKE 'pg\_toast%'
			AND (has_table_privilege(c.oid, 'INSERT') OR has_table_privilege(c.oid, 'UPDATE')
				OR has_table_privilege(c.oid, 'DELETE') OR has_table_privilege(c.oid, 'TRUNCATE'))
	),
	has_database_privilege(current_database(), 'CREATE') OR EXISTS (
		SELECT 1
		FROM pg_namespace n
		WHERE n.nspname NOT IN ('pg_catalog', 'information_schema')
			AND n.nspname NOT LIKE 'pg\_%'
			AND has_schema_privilege(n.oid, 'CREATE')
	)
FROM pg_roles r
WHERE r.rolname = current_user`

// InspectRole connects with the settings and reports what the role may do.
func InspectRole(ctx context.Context, s connection.Settings) (connection.Role, error) {
	conn, err := pgx.Connect(ctx, s.URL())
	if err != nil {
		return connection.Role{}, fmt.Errorf("cannot connect to %s:%d/%s: %w", s.Host, s.Port, s.Database, err)
	}
	defer conn.Close(ctx)

	var r connection.Role
	err = conn.QueryRow(ctx, roleQuery).Scan(&r.Name, &r.Superuser, &r.ServerVersion, &r.CanWrite, &r.CanCreate)
	if err != nil {
		return connection.Role{}, fmt.Errorf("cannot inspect the role: %w", err)
	}
	return r, nil
}
