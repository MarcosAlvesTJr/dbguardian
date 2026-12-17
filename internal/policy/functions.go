package policy

import "strings"

// Functions that change state, hold locks, read server files or run SQL passed as text.
// Custom functions are unknown here and depend on the database role and transaction mode.
var unsafeFunctions = map[string]bool{
	"pg_cancel_backend":                   true,
	"pg_terminate_backend":                true,
	"pg_reload_conf":                      true,
	"pg_rotate_logfile":                   true,
	"pg_log_backend_memory_contexts":      true,
	"pg_promote":                          true,
	"pg_switch_wal":                       true,
	"pg_create_restore_point":             true,
	"pg_backup_start":                     true,
	"pg_backup_stop":                      true,
	"pg_wal_replay_pause":                 true,
	"pg_wal_replay_resume":                true,
	"pg_import_system_collations":         true,
	"pg_export_snapshot":                  true,
	"pg_notify":                           true,
	"pg_prewarm":                          true,
	"set_config":                          true,
	"nextval":                             true,
	"setval":                              true,
	"loread":                              true,
	"lowrite":                             true,
	"pg_stat_file":                        true,
	"pg_create_physical_replication_slot": true,
	"pg_create_logical_replication_slot":  true,
	"pg_copy_physical_replication_slot":   true,
	"pg_copy_logical_replication_slot":    true,
	"pg_drop_replication_slot":            true,
	"pg_replication_slot_advance":         true,

	// These run SQL given as text, or read whole tables by name.
	"query_to_xml":                  true,
	"query_to_xmlschema":            true,
	"query_to_xml_and_xmlschema":    true,
	"cursor_to_xml":                 true,
	"table_to_xml":                  true,
	"table_to_xml_and_xmlschema":    true,
	"schema_to_xml":                 true,
	"schema_to_xml_and_xmlschema":   true,
	"database_to_xml":               true,
	"database_to_xml_and_xmlschema": true,
	"ts_stat":                       true,
	"ts_rewrite":                    true,
	"crosstab":                      true,
	"connectby":                     true,
}

var unsafeFunctionPrefixes = []string{
	"pg_sleep",
	"pg_advisory_",
	"pg_try_advisory_",
	"pg_read_",
	"pg_ls_",
	"pg_file_",
	"pg_stat_reset",
	"pg_stat_statements_reset",
	"pg_logical_",
	"pg_replication_origin_",
	"lo_",
	"dblink",
}

func isUnsafeFunction(name string) bool {
	if unsafeFunctions[name] {
		return true
	}
	for _, prefix := range unsafeFunctionPrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}
