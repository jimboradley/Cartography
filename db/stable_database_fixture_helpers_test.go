package db

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// loadStableDatabaseFixture creates a private, pre-migration copy of the
// checked-in stable SQL fixture and returns its database path. Each call gets
// a distinct file; callers must never point application code at the checked-in
// fixture itself.
func loadStableDatabaseFixture(t *testing.T) string {
	t.Helper()

	_, sourceFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate stable database fixture helper")
	}
	fixturePath := filepath.Join(filepath.Dir(sourceFile), "..", "testdata", "database-baseline", "stable-database.sql")
	fixtureSQL, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read stable database fixture: %v", err)
	}

	databasePath := filepath.Join(t.TempDir(), "stable-fixture.db")
	fixtureDB, err := sql.Open("sqlite3", databasePath+"?_foreign_keys=on")
	if err != nil {
		t.Fatalf("open isolated stable fixture: %v", err)
	}
	if _, err := fixtureDB.Exec(string(fixtureSQL)); err != nil {
		fixtureDB.Close()
		t.Fatalf("load stable database fixture: %v", err)
	}
	if err := fixtureDB.Close(); err != nil {
		t.Fatalf("close loaded stable fixture: %v", err)
	}
	return databasePath
}

// initStableDatabaseFixture loads an isolated baseline and invokes Init(), the
// same startup/schema-migration entry point used by the application. The
// returned DB is the package's global handle and is closed during test cleanup.
func initStableDatabaseFixture(t *testing.T) *sql.DB {
	t.Helper()
	databasePath := loadStableDatabaseFixture(t)
	t.Setenv("DB_PATH", databasePath)
	if err := Init(); err != nil {
		t.Fatalf("initialize stable database fixture: %v", err)
	}
	if DB == nil {
		t.Fatal("application initialization did not create a database handle")
	}
	t.Cleanup(Close)
	return DB
}

// stableFixtureColumns returns the columns present on a table, allowing tests
// to make explicit assertions about the schema before and after migrations.
func stableFixtureColumns(t *testing.T, database *sql.DB, table string) map[string]bool {
	t.Helper()
	rows, err := database.Query("SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		t.Fatalf("inspect %s schema: %v", table, err)
	}
	defer rows.Close()

	columns := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("read %s schema: %v", table, err)
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate %s schema: %v", table, err)
	}
	return columns
}

func TestStableDatabaseFixtureHelpers(t *testing.T) {
	firstPath := loadStableDatabaseFixture(t)
	secondPath := loadStableDatabaseFixture(t)
	if firstPath == secondPath {
		t.Fatal("fixture helper reused a database path; tests must receive isolated copies")
	}

	first, err := sql.Open("sqlite3", firstPath)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := sql.Open("sqlite3", secondPath)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	if _, err := first.Exec("UPDATE items SET name = 'mutated only in first copy' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	var secondName string
	if err := second.QueryRow("SELECT name FROM items WHERE id = 1").Scan(&secondName); err != nil {
		t.Fatal(err)
	}
	if secondName != "fixture-alpha milk" {
		t.Fatalf("mutating one fixture copy affected another: got %q", secondName)
	}
}

func TestStableDatabaseFixtureUsesApplicationMigrationPath(t *testing.T) {
	database := initStableDatabaseFixture(t)

	columns := stableFixtureColumns(t, database, "items")
	for _, required := range []string{"section_id", "name", "completed", "quantity", "updated_at"} {
		if !columns[required] {
			t.Errorf("migrated items table is missing %q", required)
		}
	}

	var name string
	var completed, uncertain bool
	var quantity int
	if err := database.QueryRow("SELECT name, completed, uncertain, quantity FROM items WHERE id = 1").Scan(&name, &completed, &uncertain, &quantity); err != nil {
		t.Fatal(err)
	}
	if name != "fixture-alpha milk" || !completed || !uncertain || quantity != 2 {
		t.Fatalf("candidate startup changed baseline item unexpectedly: name=%q completed=%t uncertain=%t quantity=%d", name, completed, uncertain, quantity)
	}

	// The persisted receipt was created in fixture-alpha. Resolve that
	// workspace from the fixture data rather than using DefaultWorkspaceID
	// (the Home workspace), so the replay exercises the original receipt.
	var fixtureWorkspaceID int64
	if err := database.QueryRow("SELECT id FROM workspaces WHERE name = 'fixture-alpha'").Scan(&fixtureWorkspaceID); err != nil {
		t.Fatalf("locate fixture-alpha workspace: %v", err)
	}

	// The persisted receipt must be a valid production-generated idempotency
	// record: replaying the exact operation returns its original server ID and
	// does not mutate the already-migrated database.
	const fixtureClientID = "11111111-1111-4111-8111-111111111111"
	fixtureOperation := OfflineOperation{
		ID: "22222222-2222-4222-8222-222222222222", Entity: "item", Action: "update",
		EntityID: 1, Values: map[string]json.RawMessage{"completed": json.RawMessage("true")},
	}
	replayed, err := ApplyOfflineSync(fixtureWorkspaceID, OfflineSyncRequest{
		ClientID: fixtureClientID, Operations: []OfflineOperation{fixtureOperation},
	}, nil)
	if err != nil {
		t.Fatalf("replay fixture offline operation: %v", err)
	}
	if replayed.Changed || len(replayed.Results) != 1 || replayed.Results[0].ServerID != 1 {
		t.Fatalf("fixture operation did not replay idempotently: %#v", replayed)
	}
	conflicting := fixtureOperation
	conflicting.Values = map[string]json.RawMessage{"completed": json.RawMessage("false")}
	if _, err := ApplyOfflineSync(fixtureWorkspaceID, OfflineSyncRequest{
		ClientID: fixtureClientID, Operations: []OfflineOperation{conflicting},
	}, nil); err == nil {
		t.Fatal("reusing fixture operation UUID with different payload unexpectedly succeeded")
	}

	var workspaces int
	if err := database.QueryRow("SELECT COUNT(*) FROM workspaces WHERE name IN ('fixture-alpha', 'fixture-beta')").Scan(&workspaces); err != nil {
		t.Fatal(err)
	}
	if workspaces != 2 {
		t.Fatalf("candidate startup lost baseline workspaces: got %d, want 2", workspaces)
	}
}
