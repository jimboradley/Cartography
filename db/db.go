package db

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"
)

var DB *sql.DB

func Init() error {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "./shopping.db"
	}

	// Create parent directory if it doesn't exist
	dir := filepath.Dir(dbPath)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return fmt.Errorf("create database directory %q: %w", dir, err)
		}
	}

	var err error
	// Enable WAL mode and foreign keys for better concurrency
	DB, err = sql.Open("sqlite3", dbPath+"?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return fmt.Errorf("open database %q: %w", dbPath, err)
	}

	// Test connection
	if err = DB.Ping(); err != nil {
		DB.Close()
		DB = nil
		return fmt.Errorf("connect to database %q: %w", dbPath, err)
	}

	// SQLite serializes writes; limit pool to 1 to avoid SQLITE_BUSY errors
	// and eliminate the need for retry logic on concurrent writes.
	DB.SetMaxOpenConns(1)
	DB.SetMaxIdleConns(1)
	DB.SetConnMaxLifetime(0)

	// Check compatibility before allowing schema changes.
	if err = checkDatabaseCompatibility(DB); err != nil {
		DB.Close()
		DB = nil
		return err
	}

	// Enable WAL mode explicitly (in case pragma wasn't applied via connection string)
	_, err = DB.Exec("PRAGMA journal_mode=WAL")
	if err != nil {
		log.Println("Warning: Could not enable WAL mode:", err)
	}

	// Set busy timeout to 5 seconds
	_, err = DB.Exec("PRAGMA busy_timeout=5000")
	if err != nil {
		log.Println("Warning: Could not set busy timeout:", err)
	}

	// Run legacy migrations, validate their result, then publish the version.
	if err = createTables(); err != nil {
		DB.Close()
		DB = nil
		return fmt.Errorf("initialize database schema: %w", err)
	}
	if err = validateCurrentSchema(DB); err != nil {
		DB.Close()
		DB = nil
		return fmt.Errorf("database migration did not produce a supported schema: %w", err)
	}
	if err = writeSchemaVersion(DB, CurrentSchemaVersion); err != nil {
		DB.Close()
		DB = nil
		return fmt.Errorf("record database schema version %d: %w", CurrentSchemaVersion, err)
	}
	log.Printf("Database initialized successfully (WAL mode, schema version %d)", CurrentSchemaVersion)
	return nil
}

func createTables() error {
	schema := `
	CREATE TABLE IF NOT EXISTS sections (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		sort_order INTEGER NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at INTEGER DEFAULT (strftime('%s', 'now'))
	);

	CREATE TABLE IF NOT EXISTS items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		section_id INTEGER NOT NULL,
		name TEXT NOT NULL,
		description TEXT DEFAULT '',
		completed BOOLEAN DEFAULT FALSE,
		uncertain BOOLEAN DEFAULT FALSE,
		sort_order INTEGER NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at INTEGER DEFAULT (strftime('%s', 'now')),
		FOREIGN KEY (section_id) REFERENCES sections(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS sessions (
		id TEXT PRIMARY KEY,
		expires_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS item_history (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL COLLATE NOCASE,
		last_section_id INTEGER,
		usage_count INTEGER DEFAULT 1,
		last_used_at INTEGER DEFAULT (strftime('%s', 'now')),
		UNIQUE(name COLLATE NOCASE)
	);

	CREATE TABLE IF NOT EXISTS item_list_history (
		workspace_id INTEGER NOT NULL,
		list_id INTEGER NOT NULL,
		name TEXT NOT NULL COLLATE NOCASE,
		last_section_id INTEGER NOT NULL,
		last_used_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now')),
		PRIMARY KEY (workspace_id, list_id, name COLLATE NOCASE),
		FOREIGN KEY (list_id) REFERENCES lists(id) ON DELETE CASCADE,
		FOREIGN KEY (last_section_id) REFERENCES sections(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS item_list_history_migrations (
		name TEXT PRIMARY KEY,
		applied_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now'))
	);

	CREATE TABLE IF NOT EXISTS offline_operations (
		client_id TEXT NOT NULL,
		operation_id TEXT NOT NULL,
		request_hash TEXT NOT NULL,
		server_id INTEGER NOT NULL,
		created_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now')),
		PRIMARY KEY (client_id, operation_id)
	);

	CREATE TABLE IF NOT EXISTS offline_entity_ids (
		client_id TEXT NOT NULL,
		entity TEXT NOT NULL,
		temporary_id INTEGER NOT NULL,
		server_id INTEGER NOT NULL,
		PRIMARY KEY (client_id, entity, temporary_id)
	);

	CREATE TABLE IF NOT EXISTS webhook_outbox (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		event TEXT NOT NULL,
		payload BLOB NOT NULL,
		attempts INTEGER NOT NULL DEFAULT 0,
		available_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now')),
		last_error TEXT DEFAULT '',
		created_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now'))
	);

	DROP INDEX IF EXISTS idx_items_section;
	CREATE INDEX IF NOT EXISTS idx_items_section_completed ON items(section_id, completed, sort_order);
	CREATE INDEX IF NOT EXISTS idx_sections_order ON sections(sort_order);
	CREATE INDEX IF NOT EXISTS idx_item_history_name ON item_history(name COLLATE NOCASE);
	CREATE INDEX IF NOT EXISTS idx_item_list_history_list ON item_list_history(workspace_id, list_id, last_used_at DESC);
	CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);
	CREATE INDEX IF NOT EXISTS idx_webhook_outbox_delivery ON webhook_outbox(id, available_at);
	`

	if _, err := DB.Exec(schema); err != nil {
		return fmt.Errorf("create base tables and indexes: %w", err)
	}

	// Publish the schema version only after every migration has completed.
	if err := runMigrations(); err != nil {
		return err
	}
	return nil
}

func runMigrations() error {
	// Check if updated_at column exists in sections
	var count int
	err := DB.QueryRow("SELECT COUNT(*) FROM pragma_table_info('sections') WHERE name='updated_at'").Scan(&count)
	if err != nil {
		return fmt.Errorf("check legacy migration state: %w", err)
	}

	if count == 0 {
		log.Println("Running migration: Adding updated_at to sections...")
		// SQLite doesn't support dynamic DEFAULT in ALTER TABLE, so add with NULL first
		_, err := DB.Exec("ALTER TABLE sections ADD COLUMN updated_at INTEGER")
		if err != nil {
			return fmt.Errorf("add sections.updated_at: %w", err)
		} else {
			// Set updated_at for existing rows
			_, updateErr := DB.Exec("UPDATE sections SET updated_at = strftime('%s', 'now')")
			if updateErr != nil {
				return fmt.Errorf("backfill sections.updated_at: %w", updateErr)
			}
			log.Println("Migration completed: sections.updated_at added")
		}
	}

	// Check if updated_at column exists in items
	err = DB.QueryRow("SELECT COUNT(*) FROM pragma_table_info('items') WHERE name='updated_at'").Scan(&count)
	if err != nil {
		return fmt.Errorf("check items.updated_at migration: %w", err)
	}

	if count == 0 {
		log.Println("Running migration: Adding updated_at to items...")
		// SQLite doesn't support dynamic DEFAULT in ALTER TABLE, so add with NULL first
		_, err := DB.Exec("ALTER TABLE items ADD COLUMN updated_at INTEGER")
		if err != nil {
			return fmt.Errorf("add items.updated_at: %w", err)
		} else {
			// Set updated_at for existing rows
			_, updateErr := DB.Exec("UPDATE items SET updated_at = strftime('%s', 'now')")
			if updateErr != nil {
				return fmt.Errorf("backfill items.updated_at: %w", updateErr)
			}
			log.Println("Migration completed: items.updated_at added")
		}
	}

	// Migration: Multiple lists support
	if err := migrateToMultipleLists(); err != nil { return fmt.Errorf("migrateToMultipleLists: %w", err) }

	// Migration: Templates support
	if err := migrateTemplates(); err != nil { return fmt.Errorf("migrateTemplates: %w", err) }

	// Migration: Add icon to lists
	if err := migrateListIcons(); err != nil { return fmt.Errorf("migrateListIcons: %w", err) }

	// Migration: Add quantity to items
	if err := migrateItemQuantity(); err != nil { return fmt.Errorf("migrateItemQuantity: %w", err) }

	// Migration: Add show_completed to lists
	if err := migrateListShowCompleted(); err != nil { return fmt.Errorf("migrateListShowCompleted: %w", err) }

	// Migration: Add list-wide item sort mode
	if err := migrateListSortMode(); err != nil { return fmt.Errorf("migrateListSortMode: %w", err) }

	// Migration: users, workspaces and per-workspace data
	if err := migrateWorkspaces(); err != nil {
		return fmt.Errorf("migrate workspaces: %w", err)
	}

	// Migrate the legacy shared password only once. The database remains the
	// source of truth after this point, even if APP_PASSWORD changes.
	if err := migrateSingleUserPassword(os.Getenv("APP_PASSWORD"), os.Getenv("MULTI_USER") == "true"); err != nil {
		return fmt.Errorf("migrate single-user password: %w", err)
	}

	// Ensure every list has an Uncategorized fallback. Empty sections are
	// rendered hidden, so this only becomes visible when an item lands there.
	if _, err := DB.Exec(`
		INSERT INTO sections (name, sort_order, list_id)
		SELECT 'Uncategorized', COALESCE((SELECT MAX(s2.sort_order) + 1 FROM sections s2 WHERE s2.list_id = l.id), 0), l.id FROM lists l
		WHERE NOT EXISTS (
			SELECT 1 FROM sections s
			WHERE s.list_id = l.id AND s.name = 'Uncategorized' COLLATE NOCASE
		)
	`); err != nil {
		return fmt.Errorf("ensure Uncategorized sections: %w", err)
	}

	// Seed per-list assignments from existing items once. ORDER BY ensures
	// duplicate names in one list retain the most recently updated section.
	var historyBackfillApplied int
	if err := DB.QueryRow("SELECT COUNT(*) FROM item_list_history_migrations WHERE name = 'item_list_history_backfill_v1'").Scan(&historyBackfillApplied); err != nil {
		return fmt.Errorf("check per-list history backfill: %w", err)
	} else if historyBackfillApplied == 0 {
		if _, err := DB.Exec(`
			INSERT OR IGNORE INTO item_list_history (workspace_id, list_id, name, last_section_id, last_used_at)
			SELECT l.workspace_id, s.list_id, i.name, s.id, COALESCE(i.updated_at, strftime('%s', 'now'))
			FROM items i
			JOIN sections s ON s.id = i.section_id
			JOIN lists l ON l.id = s.list_id
			JOIN item_history h ON h.workspace_id = l.workspace_id AND h.name = i.name COLLATE NOCASE
			WHERE s.list_id IS NOT NULL
			ORDER BY COALESCE(i.updated_at, 0) DESC, i.id DESC
		`); err != nil {
			return fmt.Errorf("seed per-list item history: %w", err)
		} else if _, err := DB.Exec("INSERT OR IGNORE INTO item_list_history_migrations (name) VALUES ('item_list_history_backfill_v1')"); err != nil {
			return fmt.Errorf("record per-list history backfill: %w", err)
		}
	}
	return nil
}

func migrateToMultipleLists() error {
	var count int
	if err := DB.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='lists'").Scan(&count); err != nil {
		return fmt.Errorf("check lists table: %w", err)
	}
	if count == 0 {
		log.Println("Running migration: Adding multiple lists support...")
		if _, err := DB.Exec(`
		CREATE TABLE lists (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			sort_order INTEGER NOT NULL,
			is_active BOOLEAN DEFAULT FALSE,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at INTEGER DEFAULT (strftime('%s', 'now'))
		);
		CREATE INDEX IF NOT EXISTS idx_lists_order ON lists(sort_order);
		CREATE INDEX IF NOT EXISTS idx_lists_active ON lists(is_active);
	`); err != nil {
			return fmt.Errorf("create lists table and indexes: %w", err)
		}
	}
	for _, index := range []string{
		"CREATE INDEX IF NOT EXISTS idx_lists_order ON lists(sort_order)",
		"CREATE INDEX IF NOT EXISTS idx_lists_active ON lists(is_active)",
	} {
		if _, err := DB.Exec(index); err != nil {
			return fmt.Errorf("ensure lists index: %w", err)
		}
	}
	if err := ensureColumn("sections", "list_id", "INTEGER REFERENCES lists(id) ON DELETE CASCADE"); err != nil {
		return err
	}
	if _, err := DB.Exec("CREATE INDEX IF NOT EXISTS idx_sections_list ON sections(list_id, sort_order)"); err != nil {
		return fmt.Errorf("create sections list index: %w", err)
	}
	log.Println("Migration completed: Multiple lists support added")
	return nil
}

func migrateTemplates() error {
	var count int
	if err := DB.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='templates'").Scan(&count); err != nil {
		return fmt.Errorf("check templates table: %w", err)
	}
	if count == 0 {
		log.Println("Running migration: Adding templates support...")
	}
	if _, err := DB.Exec(`
		CREATE TABLE IF NOT EXISTS templates (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			description TEXT DEFAULT '',
			sort_order INTEGER NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at INTEGER DEFAULT (strftime('%s', 'now'))
		);
		CREATE INDEX IF NOT EXISTS idx_templates_order ON templates(sort_order);
		CREATE TABLE IF NOT EXISTS template_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			template_id INTEGER NOT NULL,
			section_name TEXT NOT NULL,
			name TEXT NOT NULL,
			description TEXT DEFAULT '',
			sort_order INTEGER NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (template_id) REFERENCES templates(id) ON DELETE CASCADE
		);
		CREATE INDEX IF NOT EXISTS idx_template_items_template ON template_items(template_id, sort_order);
	`); err != nil {
		return fmt.Errorf("create templates schema: %w", err)
	}
	log.Println("Migration completed: Templates support added")
	return nil
}

func ensureColumn(table, column, definition string) error {
	var count int
	query := fmt.Sprintf("SELECT COUNT(*) FROM pragma_table_info('%s') WHERE name = ?", table)
	if err := DB.QueryRow(query, column).Scan(&count); err != nil {
		return fmt.Errorf("inspect %s.%s: %w", table, column, err)
	}
	if count > 0 {
		return nil
	}
	if _, err := DB.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, definition)); err != nil {
		return fmt.Errorf("add %s.%s: %w", table, column, err)
	}
	return nil
}

func migrateListIcons() error {
	if err := ensureColumn("lists", "icon", "TEXT DEFAULT '🛒'"); err != nil {
		return err
	}
	return nil
}

func migrateItemQuantity() error {
	return ensureColumn("items", "quantity", "INTEGER DEFAULT 0")
}

func migrateListShowCompleted() error {
	return ensureColumn("lists", "show_completed", "BOOLEAN DEFAULT TRUE")
}

func migrateListSortMode() error {
	if err := ensureColumn("lists", "sort_mode", "TEXT NOT NULL DEFAULT 'manual'"); err != nil {
		return err
	}
	if _, err := DB.Exec("UPDATE lists SET sort_mode = 'manual' WHERE sort_mode NOT IN ('manual', 'disabled')"); err != nil {
		return fmt.Errorf("normalize legacy list sort modes: %w", err)
	}
	return nil
}

func Close() {
	if DB != nil {
		DB.Close()
	}
}
