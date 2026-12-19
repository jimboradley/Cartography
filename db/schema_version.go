package db

import (
 "database/sql"
 "fmt"
 "strings"
)

const (
 CurrentSchemaVersion = 1
 MinimumSupportedSchemaVersion = 1
)

// Version 0 is the legacy, unversioned schema and is accepted only as input
// to the migration path. It is never served without successful migration.
func checkDatabaseCompatibility(database *sql.DB) error {
 var version int
 if err:=database.QueryRow("PRAGMA user_version").Scan(&version); err!=nil { return fmt.Errorf("read SQLite schema version: %w",err) }
 if version>CurrentSchemaVersion { return fmt.Errorf("database schema version %d is newer than this application supports (maximum %d); upgrade Cartography before opening this database",version,CurrentSchemaVersion) }
 if version<0 { return fmt.Errorf("database schema version %d is invalid; refusing to modify the database",version) }
 if version!=0 && version<MinimumSupportedSchemaVersion { return fmt.Errorf("database schema version %d is too old; supported versions are %d through %d",version,MinimumSupportedSchemaVersion,CurrentSchemaVersion) }
 rows,err:=database.Query("PRAGMA quick_check")
 if err!=nil { return fmt.Errorf("check SQLite database integrity: %w",err) }
 defer rows.Close()
 checks:=0
 for rows.Next() {
  var result string
  if err:=rows.Scan(&result); err!=nil { return fmt.Errorf("read SQLite integrity check: %w",err) }
  checks++
  if !strings.EqualFold(result,"ok") { return fmt.Errorf("SQLite integrity check failed: %s; restore a known-good backup before starting Cartography",result) }
 }
 if err:=rows.Err(); err!=nil { return fmt.Errorf("finish SQLite integrity check: %w",err) }
 if err:=rows.Close(); err!=nil { return fmt.Errorf("close SQLite integrity check: %w",err) }
 if checks==0 { return fmt.Errorf("SQLite integrity check returned no result; refusing to open database") }
 if version == 0 {
  if err := validateLegacyDatabase(database); err != nil { return err }
 } else if version == CurrentSchemaVersion {
  if err := validateCurrentSchema(database); err != nil {
   return fmt.Errorf("database claims schema version %d but is incomplete or unsupported: %w", version, err)
  }
 }
 return nil
}

// validateLegacyDatabase distinguishes an empty file for a fresh install from
// an unrelated or incomplete SQLite database. Only known Cartography legacy
// databases may enter the version-0 migration path.
func validateLegacyDatabase(database *sql.DB) error {
 var tables int
 if err := database.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'").Scan(&tables); err != nil {
  return fmt.Errorf("inspect unversioned database: %w", err)
 }
 if tables == 0 { return nil }
 for table, columns := range map[string][]string{
  "sections": {"id", "name", "sort_order"},
  "items": {"id", "section_id", "name"},
 } {
  rows, err := database.Query("SELECT name FROM pragma_table_info(?)", table)
  if err != nil { return fmt.Errorf("inspect legacy table %q: %w", table, err) }
  found := map[string]bool{}
  for rows.Next() {
   var name string
   if err := rows.Scan(&name); err != nil { rows.Close(); return fmt.Errorf("read legacy table %q: %w", table, err) }
   found[name] = true
  }
  if err := rows.Err(); err != nil { rows.Close(); return fmt.Errorf("read legacy table %q: %w", table, err) }
  rows.Close()
  for _, column := range columns {
   if !found[column] {
    return fmt.Errorf("unversioned database is not a recognized Cartography database: required legacy table %q column %q is missing; refusing to modify it", table, column)
   }
  }
 }
 return nil
}

func validateCurrentSchema(database *sql.DB) error {
	// Check the columns that define the current application's data contract.
	// Merely checking table names is insufficient: a partially applied legacy
	// migration can leave a table present but unusable by current queries.
	required := map[string][]string{
		"sections": {"id", "name", "sort_order", "updated_at", "list_id"},
		"items": {"id", "section_id", "name", "completed", "uncertain", "sort_order", "updated_at", "quantity"},
		"lists": {"id", "name", "sort_order", "workspace_id", "icon", "show_completed", "sort_mode"},
		"templates": {"id", "name", "sort_order", "workspace_id"},
		"template_items": {"id", "template_id", "section_name", "name", "sort_order"},
		"sessions": {"id", "expires_at", "user_id", "workspace_id"},
		"item_history": {"id", "workspace_id", "name", "last_section_id", "usage_count", "last_used_at"},
		"item_list_history": {"workspace_id", "list_id", "name", "last_section_id", "last_used_at"},
		"item_list_history_migrations": {"name", "applied_at"},
		"offline_operations": {"client_id", "operation_id", "request_hash", "server_id", "created_at"},
		"offline_entity_ids": {"client_id", "entity", "temporary_id", "server_id"},
		"webhook_outbox": {"id", "event", "payload", "attempts", "available_at", "last_error", "created_at"},
		"users": {"id", "username", "display_name", "password_hash", "is_admin", "created_at"},
		"workspaces": {"id", "name", "created_at", "icon"},
		"workspace_members": {"workspace_id", "user_id", "role"},
		"single_user_credentials": {"id", "password_hash", "legacy_migration_complete", "updated_at"},
	}
	for table, columns := range required {
		rows, err := database.Query("SELECT name FROM pragma_table_info(?)", table)
		if err != nil {
			return fmt.Errorf("inspect required table %q: %w", table, err)
		}
		found := make(map[string]bool, len(columns))
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				rows.Close()
				return fmt.Errorf("read columns for table %q: %w", table, err)
			}
			found[name] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("iterate columns for table %q: %w", table, err)
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("close schema inspection for table %q: %w", table, err)
		}
		for _, column := range columns {
			if !found[column] {
				return fmt.Errorf("required column %q is missing from table %q; database migration is incomplete", column, table)
			}
		}
	}
	return nil
}

func writeSchemaVersion(database *sql.DB,version int) error {
 tx,err:=database.Begin()
 if err!=nil { return fmt.Errorf("begin schema-version transaction: %w",err) }
 defer tx.Rollback()
 if _,err:=tx.Exec(fmt.Sprintf("PRAGMA user_version = %d",version));err!=nil { return fmt.Errorf("set schema version: %w",err) }
 if err:=tx.Commit();err!=nil { return fmt.Errorf("commit schema-version transaction: %w",err) }
 return nil
}
