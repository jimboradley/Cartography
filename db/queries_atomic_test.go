package db

import (
	"testing"

	"github.com/google/uuid"
)

func TestOfflineListFallbackKeepsRequestedPresetOrder(t *testing.T) {
	initOfflineDatabase(t)

	request := OfflineSyncRequest{
		ClientID: uuid.NewString(),
		Operations: []OfflineOperation{
			offlineOperation("list", "create", -1, map[string]interface{}{"name": "Preset"}),
			offlineOperation("section", "create", -1, map[string]interface{}{"name": "Produce", "list_id": -1, "sort_order": 0}),
			offlineOperation("section", "create", -2, map[string]interface{}{"name": "Uncategorized", "list_id": -1, "sort_order": 1}),
		},
	}

	response, err := ApplyOfflineSync(DefaultWorkspaceID, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Snapshot.Lists) != 1 || len(response.Snapshot.Sections) != 2 {
		t.Fatalf("unexpected synced snapshot: %#v", response.Snapshot)
	}

	sections := response.Snapshot.Sections
	if sections[0].Name != "Produce" || sections[0].SortOrder != 0 ||
		sections[1].Name != "Uncategorized" || sections[1].SortOrder != 1 {
		t.Fatalf("sections = %#v, want Produce(0) followed by Uncategorized(1)", sections)
	}
	if sections[0].ID == sections[1].ID {
		t.Fatalf("fallback section was duplicated: %#v", sections)
	}
}

func TestCreateListRollsBackWhenFallbackCreationFails(t *testing.T) {
	initOfflineDatabase(t)

	if _, err := DB.Exec(`
		CREATE TRIGGER fail_uncategorized_section
		BEFORE INSERT ON sections
		WHEN NEW.name = 'Uncategorized'
		BEGIN
			SELECT RAISE(ABORT, 'forced fallback creation failure');
		END
	`); err != nil {
		t.Fatal(err)
	}

	if _, err := CreateList(DefaultWorkspaceID, "Atomic list", ""); err == nil {
		t.Fatal("CreateList succeeded despite fallback section creation failing")
	}

	var count int
	if err := DB.QueryRow(
		"SELECT COUNT(*) FROM lists WHERE workspace_id = ? AND name = ?",
		DefaultWorkspaceID, "Atomic list",
	).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("CreateList left %d list rows behind after fallback creation failed", count)
	}
}
