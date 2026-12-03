package db

import "testing"

func TestItemSectionHistoryIsScopedToList(t *testing.T) {
	initOfflineDatabase(t)

	user, err := CreateUser("list-history-user", "List History", "correct horse battery", false)
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := CreateWorkspace("List History", "", user.ID)
	if err != nil {
		t.Fatal(err)
	}

	listA, err := CreateList(workspace.ID, "Groceries", "")
	if err != nil {
		t.Fatal(err)
	}
	sectionA, err := CreateSectionForList(listA.ID, "Produce")
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveItemHistory(workspace.ID, "Milk", sectionA.ID); err != nil {
		t.Fatal(err)
	}
	if err := SaveItemListHistoryForSection(workspace.ID, "Milk", sectionA.ID); err != nil {
		t.Fatal(err)
	}

	listB, err := CreateList(workspace.ID, "Camping", "")
	if err != nil {
		t.Fatal(err)
	}
	sectionBProduce, err := CreateSectionForList(listB.ID, "Produce")
	if err != nil {
		t.Fatal(err)
	}
	crossListSuggestions, err := GetItemSuggestionsForList(workspace.ID, listB.ID, "Milk", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(crossListSuggestions) != 1 || crossListSuggestions[0].LastSectionName != "Produce" || crossListSuggestions[0].HasListAssignment {
		t.Fatalf("cross-list suggestion = %#v, want the prior Produce section without a list assignment", crossListSuggestions)
	}
	if sectionBProduce.Name != "Produce" {
		t.Fatalf("unexpected cross-list section: %q", sectionBProduce.Name)
	}

	sectionB, err := CreateSectionForList(listB.ID, "Food")
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveItemHistory(workspace.ID, "Milk", sectionB.ID); err != nil {
		t.Fatal(err)
	}
	if err := SaveItemListHistoryForSection(workspace.ID, "Milk", sectionB.ID); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		listID          int64
		wantSectionID   int64
		wantSectionName string
	}{
		{listA.ID, sectionA.ID, "Produce"},
		{listB.ID, sectionB.ID, "Food"},
	} {
		suggestions, err := GetItemSuggestionsForList(workspace.ID, test.listID, "Milk", 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(suggestions) != 1 {
			t.Fatalf("list %d returned %d suggestions, want 1", test.listID, len(suggestions))
		}
		got := suggestions[0]
		if got.LastSectionID != test.wantSectionID || got.LastSectionName != test.wantSectionName || !got.HasListAssignment {
			t.Fatalf("list %d suggestion assignment = (%d, %q, %t), want (%d, %q, true)",
				test.listID, got.LastSectionID, got.LastSectionName, got.HasListAssignment,
				test.wantSectionID, test.wantSectionName)
		}
		allSuggestions, err := GetAllItemSuggestionsForList(workspace.ID, test.listID, 10)
		if err != nil || len(allSuggestions) != 1 || allSuggestions[0].LastSectionID != test.wantSectionID {
			t.Fatalf("offline cache for list %d = %#v (err %v)", test.listID, allSuggestions, err)
		}
	}

	sections, err := GetSectionsByList(listA.ID)
	if err != nil {
		t.Fatal(err)
	}
	hasFallback := false
	for _, section := range sections {
		if section.Name == "Uncategorized" {
			hasFallback = true
			break
		}
	}
	if !hasFallback {
		t.Fatal("new lists must include the Uncategorized fallback section")
	}
}
