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
 if checks==0 { return fmt.Errorf("SQLite integrity check returned no result; refusing to open database") }
 return nil
}

func validateCurrentSchema(database *sql.DB) error {
 required:=[]string{"sections","items","lists","templates","template_items","sessions","item_history","item_list_history","item_list_history_migrations","offline_operations","offline_entity_ids","webhook_outbox","users","workspaces","workspace_members","single_user_credentials"}
 for _,table:=range required {
  var count int
  if err:=database.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?",table).Scan(&count);err!=nil { return fmt.Errorf("inspect required table %q: %w",table,err) }
  if count!=1 { return fmt.Errorf("required table %q is missing",table) }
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
