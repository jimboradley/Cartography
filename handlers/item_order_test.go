package handlers

import (
	"encoding/json"
	"os"
	"reflect"
	"shopping-list/db"
	"testing"
)

func TestCompletionOrderMatchesClientFixtures(t *testing.T) {
	initTestDatabase(t)
	var fixtures struct {
		Items []struct {
			ID        int    `json:"id"`
			Name      string `json:"name"`
			SortOrder int    `json:"sort_order"`
		} `json:"items"`
		Orders map[string][]int `json:"orders"`
	}
	data, err := os.ReadFile("../test/item-order-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatal(err)
	}
	list, err := db.CreateList(db.DefaultWorkspaceID, "Ordering", "cart")
	if err != nil {
		t.Fatal(err)
	}
	section, err := db.CreateSectionForList(list.ID, "Food")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[int64]int{}
	for _, fixture := range fixtures.Items {
		item, err := db.CreateItem(section.ID, fixture.Name, "", 1)
		if err != nil {
			t.Fatal(err)
		}
		ids[item.ID] = fixture.ID
		if _, err := db.DB.Exec("UPDATE items SET sort_order = ? WHERE id = ?", fixture.SortOrder, item.ID); err != nil {
			t.Fatal(err)
		}
	}
	for mode, expected := range fixtures.Orders {
		t.Run(mode, func(t *testing.T) {
			if _, err := db.UpdateSectionSortMode(section.ID, mode); err != nil {
				t.Fatal(err)
			}
			for _, completed := range []bool{true, false} {
				for id := range ids {
					if _, _, err := db.SetItemCompleted(id, completed); err != nil {
						t.Fatal(err)
					}
				}
				items, err := db.GetItemsBySection(section.ID)
				if err != nil {
					t.Fatal(err)
				}
				actual := make([]int, 0, len(items))
				for _, item := range items {
					actual = append(actual, ids[item.ID])
				}
				if !reflect.DeepEqual(actual, expected) {
					t.Fatalf("completed=%v: got %v, want %v", completed, actual, expected)
				}
			}
		})
	}
}


func TestListSortModeAppliesToEverySection(t *testing.T) {
	initTestDatabase(t)
	list, err := db.CreateList(db.DefaultWorkspaceID, "Global ordering", "cart")
	if err != nil {
		t.Fatal(err)
	}
	sections := make([]*db.Section, 0, 3)
	for _, name := range []string{"Produce", "Dairy"} {
		section, err := db.CreateSectionForList(list.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		sections = append(sections, section)
	}
	for index, name := range []string{"Zucchini", "Apple", "Yogurt", "Banana"} {
		section := sections[index/2]
		if _, err := db.CreateItem(section.ID, name, "", 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.UpdateListSortMode(list.ID, "alphabetical"); err != nil {
		t.Fatal(err)
	}
	for index, want := range [][]string{{"Apple", "Zucchini"}, {"Banana", "Yogurt"}} {
		items, err := db.GetItemsBySection(sections[index].ID)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(items))
		for _, item := range items {
			got = append(got, item.Name)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("section %q sorted as %v, want %v", sections[index].Name, got, want)
		}
	}
	newSection, err := db.CreateSectionForList(list.ID, "Frozen")
	if err != nil {
		t.Fatal(err)
	}
	if newSection.SortMode != "alphabetical" {
		t.Fatalf("new section sort mode = %q, want inherited list mode", newSection.SortMode)
	}
	if _, err := db.CreateItem(newSection.ID, "Peas", "", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateItem(newSection.ID, "Corn", "", 1); err != nil {
		t.Fatal(err)
	}
	items, err := db.GetItemsBySection(newSection.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Name != "Corn" || items[1].Name != "Peas" {
		t.Fatalf("new section did not use list sorting: %#v", items)
	}
	if _, err := db.UpdateListSortMode(list.ID, "manual"); err != nil {
		t.Fatal(err)
	}
	items, err = db.GetItemsBySection(sections[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Name != "Zucchini" || items[1].Name != "Apple" {
		t.Fatalf("manual mode did not restore saved order: %#v", items)
	}
}

