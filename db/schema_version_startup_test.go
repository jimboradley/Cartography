package db

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitFreshDatabaseRecordsSupportedSchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fresh.db")
	t.Setenv("DB_PATH", path)
	if err := Init(); err != nil {
		t.Fatalf("initialize fresh database: %v", err)
	}
	defer Close()

	var version int
	if err := DB.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != CurrentSchemaVersion {
		t.Fatalf("schema version = %d, want %d", version, CurrentSchemaVersion)
	}
	if err := validateCurrentSchema(DB); err != nil {
		t.Fatalf("fresh database does not satisfy current schema: %v", err)
	}
}

func TestInitRetriesUnversionedPartiallyCompletedUpgradeWithoutDataLoss(t *testing.T) {
	path := loadStableDatabaseFixture(t)
	// Simulate an interrupted migration that added these columns but stopped
	// before backfilling existing rows.
	legacy, err := sql.Open("sqlite3", path)
	if err != nil { t.Fatal(err) }
	if _, err := legacy.Exec("UPDATE sections SET updated_at = NULL; UPDATE items SET updated_at = NULL"); err != nil {
		legacy.Close()
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil { t.Fatal(err) }
	t.Setenv("DB_PATH", path)

	if err := Init(); err != nil {
		t.Fatalf("first initialization: %v", err)
	}
	var nullSectionTimes, nullItemTimes int
	if err := DB.QueryRow("SELECT COUNT(*) FROM sections WHERE updated_at IS NULL").Scan(&nullSectionTimes); err != nil { t.Fatal(err) }
	if err := DB.QueryRow("SELECT COUNT(*) FROM items WHERE updated_at IS NULL").Scan(&nullItemTimes); err != nil { t.Fatal(err) }
	if nullSectionTimes != 0 || nullItemTimes != 0 {
		t.Fatalf("startup did not finish interrupted timestamp backfill: sections=%d items=%d", nullSectionTimes, nullItemTimes)
	}
	var beforeItems, beforeWorkspaces int
	if err := DB.QueryRow("SELECT COUNT(*) FROM items").Scan(&beforeItems); err != nil {
		t.Fatal(err)
	}
	if err := DB.QueryRow("SELECT COUNT(*) FROM workspaces").Scan(&beforeWorkspaces); err != nil {
		t.Fatal(err)
	}

	// Simulate a crash after idempotent migrations committed but before the
	// version marker was persisted. Startup must safely rerun those migrations.
	if _, err := DB.Exec("PRAGMA user_version = 0"); err != nil {
		t.Fatal(err)
	}
	Close()

	if err := Init(); err != nil {
		t.Fatalf("retry initialization: %v", err)
	}
	defer Close()

	var version, afterItems, afterWorkspaces int
	if err := DB.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := DB.QueryRow("SELECT COUNT(*) FROM items").Scan(&afterItems); err != nil {
		t.Fatal(err)
	}
	if err := DB.QueryRow("SELECT COUNT(*) FROM workspaces").Scan(&afterWorkspaces); err != nil {
		t.Fatal(err)
	}
	if version != CurrentSchemaVersion {
		t.Fatalf("retry recorded schema version %d, want %d", version, CurrentSchemaVersion)
	}
	if afterItems != beforeItems || afterWorkspaces != beforeWorkspaces {
		t.Fatalf("retry changed preserved data: items %d -> %d, workspaces %d -> %d",
			beforeItems, afterItems, beforeWorkspaces, afterWorkspaces)
	}
}

func TestInitRejectsNewerSchemaWithoutChangingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "newer.db")
	raw, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec("CREATE TABLE sentinel (value TEXT); INSERT INTO sentinel VALUES ('preserve me'); PRAGMA user_version = 999"); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	var originalJournalMode string
	if err := raw.QueryRow("PRAGMA journal_mode").Scan(&originalJournalMode); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DB_PATH", path)
	if err := Init(); err == nil {
		t.Fatal("Init unexpectedly accepted a newer database schema")
	}
	if DB != nil {
		t.Fatal("Init left a database handle open after rejecting an unsupported schema")
	}
	check, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	var version int
	var sentinel string
	var journalMode string
	if err := check.QueryRow("PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(journalMode, originalJournalMode) {
		t.Fatalf("rejected database journal mode changed: got %q, want %q", journalMode, originalJournalMode)
	}
	if err := check.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := check.QueryRow("SELECT value FROM sentinel").Scan(&sentinel); err != nil {
		t.Fatal(err)
	}
	if version != 999 || sentinel != "preserve me" {
		t.Fatalf("unsupported database was modified: version=%d sentinel=%q", version, sentinel)
	}
}

func TestMigrateToMultipleListsRepairsPartiallyCreatedListsTable(t *testing.T) {
	d, err := sql.Open("sqlite3", ":memory:")
	if err != nil { t.Fatal(err) }
	previous := DB
	DB = d
	t.Cleanup(func() { d.Close(); DB = previous })

	// Simulate a crash after lists was created but before sections.list_id and
	// its indexes were installed.
	if _, err := d.Exec(`
		CREATE TABLE lists (
			id INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			sort_order INTEGER NOT NULL,
			is_active BOOLEAN DEFAULT FALSE
		);
		CREATE TABLE sections (
			id INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			sort_order INTEGER NOT NULL
		);
	`); err != nil { t.Fatal(err) }

	if err := migrateToMultipleLists(); err != nil {
		t.Fatalf("retry multiple-lists migration: %v", err)
	}
	columns := map[string]bool{}
	rows, err := d.Query("SELECT name FROM pragma_table_info('sections')")
	if err != nil { t.Fatal(err) }
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil { rows.Close(); t.Fatal(err) }
		columns[name] = true
	}
	if err := rows.Close(); err != nil { t.Fatal(err) }
	if !columns["list_id"] { t.Fatal("retry did not add sections.list_id") }

	var indexes int
	if err := d.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name IN ('idx_lists_order','idx_lists_active','idx_sections_list')").Scan(&indexes); err != nil {
		t.Fatal(err)
	}
	if indexes != 3 { t.Fatalf("retry created %d of 3 required indexes", indexes) }
}
