package db

import (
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
		ID: "22222222-2222-4222-8222-222222222222", Entity: "item", Action: "update",
		EntityID: alpha.item.ID,
		Values: map[string]json.RawMessage{"completed": json.RawMessage("true")},
	}
	// Seed the receipt through the same production sync path that validates
	// UUIDs, fingerprints the request, and atomically persists the receipt.
	fixtureSync, err := ApplyOfflineSync(alpha.workspace.ID, OfflineSyncRequest{
		ClientID: fixtureClientID, Operations: []OfflineOperation{fixtureOperation},
	}, nil)
	if err != nil {
		t.Fatalf("seed fixture offline operation through ApplyOfflineSync: %v", err)
	}
	if len(fixtureSync.Results) != 1 || fixtureSync.Results[0].ServerID != alpha.item.ID {
		t.Fatalf("unexpected fixture offline sync result: %#v", fixtureSync)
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

	// Assert the fixture's domain meaning before exporting it. These checks
	// intentionally query persisted rows rather than trusting successful API
	// return values: a reproducible but incomplete fixture is still incorrect.
	assertCount := func(label, query string, args ...interface{}) {
		t.Helper()
		var count int
		if err := DB.QueryRow(query, args...).Scan(&count); err != nil {
			t.Fatalf("%s: count query failed: %v", label, err)
		}
		if count != 1 {
			t.Fatalf("%s: got %d matching rows, want exactly 1", label, count)
		}
	}
	assertCount("default Home workspace", "SELECT COUNT(*) FROM workspaces WHERE name = 'Home'")
	assertCount("alpha workspace membership", "SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ? AND role = 'owner'", alpha.workspace.ID, alpha.user.ID)
	assertCount("beta workspace membership", "SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ? AND role = 'owner'", beta.workspace.ID, beta.user.ID)
	assertCount("alpha list belongs to alpha workspace", "SELECT COUNT(*) FROM lists WHERE id = ? AND workspace_id = ?", alpha.list.ID, alpha.workspace.ID)
	assertCount("beta list belongs to beta workspace", "SELECT COUNT(*) FROM lists WHERE id = ? AND workspace_id = ?", beta.list.ID, beta.workspace.ID)
	assertCount("alpha item relationship and state", "SELECT COUNT(*) FROM items i JOIN sections s ON s.id = i.section_id JOIN lists l ON l.id = s.list_id WHERE i.id = ? AND i.name = ? AND i.completed = TRUE AND i.uncertain = TRUE AND i.quantity = 2 AND l.workspace_id = ?", alpha.item.ID, alpha.item.Name, alpha.workspace.ID)
	assertCount("beta item relationship", "SELECT COUNT(*) FROM items i JOIN sections s ON s.id = i.section_id JOIN lists l ON l.id = s.list_id WHERE i.id = ? AND l.workspace_id = ?", beta.item.ID, beta.workspace.ID)
	assertCount("alpha session ownership", "SELECT COUNT(*) FROM sessions WHERE id = 'fixture-session-alpha' AND user_id = ? AND workspace_id = ? AND expires_at = 4102444800", alpha.user.ID, alpha.workspace.ID)
	assertCount("alpha global item history", "SELECT COUNT(*) FROM item_history WHERE workspace_id = ? AND name = ? COLLATE NOCASE AND last_section_id = ?", alpha.workspace.ID, alpha.item.Name, alpha.section.ID)
	assertCount("beta per-list item history", "SELECT COUNT(*) FROM item_list_history WHERE workspace_id = ? AND list_id = ? AND name = 'Oat milk' COLLATE NOCASE AND last_section_id = ?", beta.workspace.ID, beta.list.ID, beta.section.ID)
	assertCount("offline temporary-ID mapping", "SELECT COUNT(*) FROM offline_entity_ids WHERE client_id = ? AND entity = 'item' AND temporary_id = -1 AND server_id = ?", fixtureClientID, alpha.item.ID)
	assertCount("offline operation receipt", "SELECT COUNT(*) FROM offline_operations WHERE client_id = ? AND operation_id = ? AND server_id = ?", fixtureClientID, fixtureOperation.ID, alpha.item.ID)
	assertCount("template belongs to alpha workspace", "SELECT COUNT(*) FROM templates WHERE id = ? AND workspace_id = ? AND name = 'Fixture pantry'", template.ID, alpha.workspace.ID)
	assertCount("template child relationship", "SELECT COUNT(*) FROM template_items WHERE template_id = ? AND section_name = 'Dairy' AND name = 'Oat milk' AND description = 'Unsweetened'", template.ID)
	assertCount("pending webhook outbox state", "SELECT COUNT(*) FROM webhook_outbox WHERE event = 'item.created' AND attempts = 2 AND available_at = 1767225600 AND last_error = 'fixture-only prior delivery failure' AND created_at = 1767225600")

	var webhookPayload []byte
	if err := DB.QueryRow("SELECT payload FROM webhook_outbox WHERE event = 'item.created'").Scan(&webhookPayload); err != nil {
		t.Fatalf("read fixture webhook payload: %v", err)
	}
	var webhook struct {
		ID        string `json:"id"`
		Event     string `json:"event"`
		Timestamp string `json:"timestamp"`
		Data      struct {
			Item struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"item"`
		} `json:"data"`
	}
	if err := json.Unmarshal(webhookPayload, &webhook); err != nil {
		t.Fatalf("decode fixture webhook payload: %v", err)
	}
	if webhook.ID != "11111111111111111111111111111111" || webhook.Event != "item.created" ||
		webhook.Timestamp != "2026-01-01T00:00:00Z" || webhook.Data.Item.ID != alpha.item.ID ||
		webhook.Data.Item.Name != alpha.item.Name {
		t.Fatalf("fixture webhook payload does not describe alpha item: %#v", webhook)
	}

	// VACUUM INTO produces a self-contained SQLite database (not a WAL-dependent
	// copy) suitable for checking into testdata and cloning in later tests.
	if _, err := DB.Exec("VACUUM INTO ?", output); err != nil {
		t.Fatalf("write stable fixture: %v", err)
	}
}
