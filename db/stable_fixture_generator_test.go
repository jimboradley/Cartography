package db

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestWriteStableDatabaseFixture is copied into the pinned baseline checkout by
// scripts/generate-stable-database-fixture.sh. Keeping the generator in package
// db lets it use that revision's real Init and schema migrations.
func TestWriteStableDatabaseFixture(t *testing.T) {
	output := os.Getenv("STABLE_FIXTURE_DB_PATH")
	if output == "" {
		t.Skip("set STABLE_FIXTURE_DB_PATH to generate the pinned database fixture")
	}
	if err := os.MkdirAll(filepath.Dir(output), 0700); err != nil {
		t.Fatal(err)
	}
	initOfflineDatabase(t)

	// The baseline includes the default Home workspace plus two independent
	// households with representative users, memberships, lists, sections,
	// items, history, offline-sync state, templates, and a pending webhook.
	alpha := newHousehold(t, "fixture-alpha")
	beta := newHousehold(t, "fixture-beta")

	if _, err := CreateList(alpha.workspace.ID, "Weekend", "🛒"); err != nil {
		t.Fatal(err)
	}
	if _, err := DB.Exec(`UPDATE items SET completed = TRUE, uncertain = TRUE, quantity = 2 WHERE id = ?`, alpha.item.ID); err != nil {
		t.Fatal(err)
	}
	if err := SaveItemHistory(beta.workspace.ID, "Oat milk", beta.section.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := DB.Exec(
		"INSERT INTO item_list_history (workspace_id, list_id, name, last_section_id, last_used_at) VALUES (?, ?, ?, ?, 1767225600)",
		beta.workspace.ID, beta.list.ID, "Oat milk", beta.section.ID,
	); err != nil {
		t.Fatal(err)
	}
	if err := CreateUserSession("fixture-session-alpha", 4102444800, alpha.user.ID, alpha.workspace.ID); err != nil {
		t.Fatal(err)
	}

	// Preserve representative offline-sync receipts and temporary-ID mappings.
	// These are intentionally synthetic and isolated to the fixture client.
	const fixtureClientID = "11111111-1111-4111-8111-111111111111"
	if _, err := DB.Exec(
		"INSERT INTO offline_entity_ids (client_id, entity, temporary_id, server_id) VALUES (?, 'item', -1, ?)",
		fixtureClientID, alpha.item.ID,
	); err != nil {
		t.Fatal(err)
	}
	fixtureOperation := OfflineOperation{
		ID: "fixture-operation-alpha", Entity: "item", Action: "update",
		EntityID: alpha.item.ID,
		Values: map[string]json.RawMessage{"completed": json.RawMessage("true")},
	}
	encodedOperation, err := json.Marshal(fixtureOperation)
	if err != nil {
		t.Fatal(err)
	}
	operationDigest := sha256.Sum256(encodedOperation)
	if _, err := DB.Exec(
		"INSERT INTO offline_operations (client_id, operation_id, request_hash, server_id) VALUES (?, ?, ?, ?)",
		fixtureClientID, fixtureOperation.ID, hex.EncodeToString(operationDigest[:]), alpha.item.ID,
	); err != nil {
		t.Fatal(err)
	}

	// Seed a real template and child row through the application's database API.
	template, err := CreateTemplate(alpha.workspace.ID, "Fixture pantry", "Representative saved list")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AddTemplateItem(template.ID, "Dairy", "Oat milk", "Unsweetened"); err != nil {
		t.Fatal(err)
	}

	// Keep a pending event in the durable outbox. Its envelope matches the
	// webhook package's Event contract; the dispatcher is not started here.
	const fixtureWebhookPayload = `{"id":"11111111111111111111111111111111","event":"item.created","timestamp":"2026-01-01T00:00:00Z","data":{"item":{"id":1,"name":"fixture-alpha milk"}}}`
	if _, err := DB.Exec(
		"INSERT INTO webhook_outbox (event, payload, attempts, available_at, last_error, created_at) VALUES (?, ?, 2, 1767225600, ?, 1767225600)",
		"item.created", []byte(fixtureWebhookPayload), "fixture-only prior delivery failure",
	); err != nil {
		t.Fatal(err)
	}

	// Normalize generated values so rerunning this harness produces a byte-for-
	// byte stable SQL dump. CreateUser normally salts bcrypt hashes randomly;
	// this precomputed hash is for the fixed fixture password used above.
	const fixturePasswordHash = "$2a$10$5UKwaDayGTf8h21XKAyXZ.O0DUj5ZNRItMNihGpcUVWFglFPiVHtm"
	for _, statement := range []string{
		"UPDATE users SET password_hash = '" + fixturePasswordHash + "', created_at = 1767225600",
		"UPDATE workspaces SET created_at = 1767225600",
		"UPDATE lists SET created_at = '2026-01-01 00:00:00', updated_at = 1767225600",
		"UPDATE sections SET created_at = '2026-01-01 00:00:00', updated_at = 1767225600",
		"UPDATE items SET created_at = '2026-01-01 00:00:00', updated_at = 1767225600",
		"UPDATE item_history SET last_used_at = 1767225600",
		"UPDATE item_list_history SET last_used_at = 1767225600",
		"UPDATE item_list_history_migrations SET applied_at = 1767225600",
		"UPDATE single_user_credentials SET updated_at = 1767225600",
		"UPDATE offline_operations SET created_at = 1767225600",
		"UPDATE webhook_outbox SET available_at = 1767225600, created_at = 1767225600",
		"UPDATE templates SET created_at = '2026-01-01 00:00:00', updated_at = 1767225600",
		"UPDATE template_items SET created_at = '2026-01-01 00:00:00'",
	} {
		if _, err := DB.Exec(statement); err != nil {
			t.Fatalf("normalize fixture data: %v", err)
		}
	}
	if _, err := Authenticate("fixture-alpha-user", "correct horse battery"); err != nil {
		t.Fatalf("verify deterministic fixture credential: %v", err)
	}

	// VACUUM INTO produces a self-contained SQLite database (not a WAL-dependent
	// copy) suitable for checking into testdata and cloning in later tests.
	if _, err := DB.Exec("VACUUM INTO ?", output); err != nil {
		t.Fatalf("write stable fixture: %v", err)
	}
}
