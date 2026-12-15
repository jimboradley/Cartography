package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"shopping-list/db"
	"strconv"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestListSnapshotsAndStatsRemainScopedWhenAnotherTabChangesActiveList(t *testing.T) {
	initTestDatabase(t)
	requested, err := db.CreateList(db.DefaultWorkspaceID, "Open on phone", "cart")
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreateList(db.DefaultWorkspaceID, "Open on another phone", "cart")
	if err != nil {
		t.Fatal(err)
	}
	section, err := db.CreateSectionForList(requested.ID, "Groceries")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Milk", "Bread"} {
		item, err := db.CreateItem(section.ID, name, "", 1)
		if err != nil {
			t.Fatal(err)
		}
		if name == "Milk" {
			if _, _, err := db.SetItemCompleted(item.ID, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := db.SetActiveList(other.ID); err != nil {
		t.Fatal(err)
	}
	app := fiber.New()
	app.Get("/stats", GetStats)
	app.Get("/api/data", GetAllData)
	query := "?list_id=" + strconv.FormatInt(requested.ID, 10)
	want := db.Stats{TotalItems: 2, CompletedItems: 1, Percentage: 50}

	for _, endpoint := range []string{"/stats", "/api/data"} {
		for _, scoped := range []bool{true, false} {
			path := endpoint
			if scoped {
				path += query
			}
			t.Run(path, func(t *testing.T) {
				resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("status = %d", resp.StatusCode)
				}
				var stats db.Stats
				if endpoint == "/stats" {
					if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil {
						t.Fatal(err)
					}
				} else {
					var snapshot struct {
						Sections []db.Section `json:"sections"`
						Stats    db.Stats     `json:"stats"`
					}
					if err := json.NewDecoder(resp.Body).Decode(&snapshot); err != nil {
						t.Fatal(err)
					}
					stats = snapshot.Stats
					if scoped {
						var groceries *db.Section
						for index := range snapshot.Sections {
							if snapshot.Sections[index].ID == section.ID {
								groceries = &snapshot.Sections[index]
							}
						}
						if len(snapshot.Sections) != 2 || groceries == nil || len(groceries.Items) != 2 {
							t.Fatalf("wrong list snapshot: %#v", snapshot.Sections)
						}
					} else if len(snapshot.Sections) != 1 || snapshot.Sections[0].Name != "Uncategorized" {
						t.Fatalf("legacy endpoint should contain only its empty fallback section: %#v", snapshot.Sections)
					}
				}
				expected := db.Stats{}
				if scoped {
					expected = want
				}
				if stats != expected {
					t.Fatalf("stats = %#v, want %#v", stats, expected)
				}
			})
		}
	}
	active, err := db.GetActiveList(db.DefaultWorkspaceID)
	if err != nil || active.ID != other.ID {
		t.Fatalf("scoped reads changed active list: %#v, %v", active, err)
	}
}

func TestListScopedEndpointsRejectInvalidIDs(t *testing.T) {
	app := fiber.New()
	app.Get("/stats", GetStats)
	app.Get("/api/data", GetAllData)
	for _, endpoint := range []string{"/stats", "/api/data"} {
		for _, value := range []string{"", "abc", "0", "-1", "9223372036854775808"} {
			path := endpoint + "?list_id=" + value
			t.Run(path, func(t *testing.T) {
				resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusBadRequest {
					t.Fatalf("status = %d, want 400", resp.StatusCode)
				}
			})
		}
	}
}

// Deleting completed items must target the list rendered in the requesting tab,
// even after another tab changes the workspace's active list.
func TestDeleteCompletedItemsRemainsScopedWhenAnotherTabChangesActiveList(t *testing.T) {
	initTestDatabase(t)
	requested, err := db.CreateList(db.DefaultWorkspaceID, "Open on phone", "cart")
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreateList(db.DefaultWorkspaceID, "Open on another phone", "cart")
	if err != nil {
		t.Fatal(err)
	}

	createCompleted := func(listID int64, name string) *db.Item {
		t.Helper()
		section, err := db.CreateSectionForList(listID, name+" section")
		if err != nil {
			t.Fatal(err)
		}
		item, err := db.CreateItem(section.ID, name, "", 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := db.SetItemCompleted(item.ID, true); err != nil {
			t.Fatal(err)
		}
		return item
	}
	requestedItem := createCompleted(requested.ID, "Requested milk")
	otherItem := createCompleted(other.ID, "Other bread")
	if err := db.SetActiveList(other.ID); err != nil {
		t.Fatal(err)
	}

	app := fiber.New()
	app.Post("/items/delete-completed", DeleteCompletedItems)
	path := "/items/delete-completed?list_id=" + strconv.FormatInt(requested.ID, 10)
	resp, err := app.Test(httptest.NewRequest(http.MethodPost, path, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var result struct {
		Deleted int `json:"deleted"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Deleted != 1 {
		t.Fatalf("deleted = %d, want 1", result.Deleted)
	}
	if _, err := db.GetItemByID(requestedItem.ID); err == nil {
		t.Fatal("completed item in the requested list was not deleted")
	}
	if item, err := db.GetItemByID(otherItem.ID); err != nil || !item.Completed {
		t.Fatalf("completed item in the other active list was deleted: item=%#v err=%v", item, err)
	}
	active, err := db.GetActiveList(db.DefaultWorkspaceID)
	if err != nil || active.ID != other.ID {
		t.Fatalf("delete changed active list: %#v, %v", active, err)
	}
}

func TestDeleteCompletedItemsRejectsMissingOrForeignList(t *testing.T) {
	initTestDatabase(t)
	own, err := db.CreateList(db.DefaultWorkspaceID, "Own list", "cart")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := db.CreateUser("foreign-owner", "Foreign", "correct horse battery", false)
	if err != nil {
		t.Fatal(err)
	}
	foreignWorkspace, err := db.CreateWorkspace("Other workspace", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := db.CreateList(foreignWorkspace.ID, "Foreign list", "cart")
	if err != nil {
		t.Fatal(err)
	}
	section, err := db.CreateSectionForList(own.ID, "Food")
	if err != nil {
		t.Fatal(err)
	}
	item, err := db.CreateItem(section.ID, "Milk", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.SetItemCompleted(item.ID, true); err != nil {
		t.Fatal(err)
	}

	app := fiber.New()
	app.Post("/items/delete-completed", DeleteCompletedItems)
	for _, path := range []string{
		"/items/delete-completed",
		"/items/delete-completed?list_id=" + strconv.FormatInt(foreign.ID, 10),
	} {
		resp, err := app.Test(httptest.NewRequest(http.MethodPost, path, nil))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()

		want := http.StatusBadRequest
		if path != "/items/delete-completed" {
			want = http.StatusNotFound
		}
		if resp.StatusCode != want {
			t.Errorf("%s status = %d, want %d", path, resp.StatusCode, want)
		}
	}
	if current, err := db.GetItemByID(item.ID); err != nil || !current.Completed {
		t.Fatalf("rejected request deleted own list item: item=%#v err=%v", current, err)
	}
}
