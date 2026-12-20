package main

import (
	"encoding/json"
	"os/exec"
	"strings"
	"strconv"
	"testing"
)

func renderOfflineParityItem(t *testing.T, item parityItemFixture, sections []paritySectionFixture) string {
	t.Helper()
	offlineSections := make([]map[string]any, 0, len(sections))
	for _, section := range sections {
		offlineSections = append(offlineSections, map[string]any{
			"id": section.ID, "name": section.Name, "sort_order": 0, "sort_mode": section.SortMode,
		})
	}
	input, err := json.Marshal(map[string]any{
		"item": map[string]any{
			"id": item.ID, "section_id": item.SectionID, "name": item.Name,
			"description": item.Description, "quantity": item.Quantity,
			"completed": item.Completed, "uncertain": item.Uncertain, "sort_order": item.SortOrder,
		},
		"sections": offlineSections,
	})
	if err != nil {
		t.Fatalf("marshal offline item fixture: %v", err)
	}
	const script = "const v=require('./static/offline-view.js'); const x=JSON.parse(process.argv[1]); console.log(v.item(x.item,x.sections));"
	output, err := exec.Command("node", "-e", script, string(input)).Output()
	if err != nil {
		t.Fatalf("render offline item with Node: %v", err)
	}
	return string(output)
}

func TestOnlineOfflineItemStateAccessibilityAndActionParity(t *testing.T) {
	payload := `A&B <fresh> "quoted" 'single'`
	sections := []paritySectionFixture{
		{ID: 12, Name: "Produce", SortMode: "manual"},
		{ID: 13, Name: "Dairy", SortMode: "manual"},
	}
	scenarios := []struct {
		name string
		item parityItemFixture
	}{
		{"active", parityItemFixture{ID: 27, SectionID: 12, Name: payload, Description: payload, Quantity: 2, SortOrder: 3}},
		{"uncertain", parityItemFixture{ID: 28, SectionID: 12, Name: "Milk", Description: "Keep chilled", Quantity: 1, SortOrder: 4, Uncertain: true}},
		{"completed", parityItemFixture{ID: 29, SectionID: 12, Name: "Bread", Completed: true, SortOrder: 5}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			item := scenario.item
			online := renderParityTemplate(t, "partials/item", map[string]any{"Item": item, "Sections": sections})
			offline := renderOfflineParityItem(t, item, sections)

			for _, rendered := range []struct{ label, markup string }{{"online", online}, {"offline", offline}} {
				root, ok := parityFindTag(rendered.markup, func(tag parityTag) bool {
					return tag.attrs["id"] == "item-"+itoa(item.ID)
				})
				if !ok {
					t.Fatalf("%s item root missing", rendered.label)
				}
				for _, attr := range []string{"id", "data-item-id", "data-section-id", "data-completed", "data-sort-order", "data-sort-name"} {
					if got := parityRequiredAttr(t, root, attr); got == "" && attr != "data-sort-name" {
						t.Errorf("%s root %s unexpectedly empty", rendered.label, attr)
					}
				}
				checkbox, ok := parityFindTag(rendered.markup, func(tag parityTag) bool {
					return tag.attrs["role"] == "checkbox"
				})
				if !ok {
					t.Fatalf("%s checkbox missing", rendered.label)
				}
				if got, want := parityRequiredAttr(t, checkbox, "aria-checked"), boolString(item.Completed); got != want {
					t.Errorf("%s aria-checked = %q, want %q", rendered.label, got, want)
				}
				if got := parityRequiredAttr(t, checkbox, "aria-label"); got != item.Name {
					t.Errorf("%s accessible label = %q, want %q", rendered.label, got, item.Name)
				}
			}

			for _, attr := range []string{"data-item-name", "data-item-description", "data-item-quantity", "data-section-id", "data-uncertain"} {
				if got, want := semanticAttributeInTag(t, online, "open-mobile-action", attr), semanticAttributeInTag(t, offline, "open-mobile-action", attr); got != want {
					t.Errorf("mobile action %s differs: online=%q offline=%q", attr, got, want)
				}
			}
			for _, hook := range []string{"toggleItem(", "toggleUncertainFetch(", "editItem(", "moveItemDesktop(", "deleteItemDirect(", "open-mobile-action"} {
				if !strings.Contains(online, hook) || !strings.Contains(offline, hook) {
					t.Errorf("action hook %q missing (online=%t offline=%t)", hook, strings.Contains(online, hook), strings.Contains(offline, hook))
				}
			}
			if item.Completed {
				for label, markup := range map[string]string{"online": online, "offline": offline} {
					if !strings.Contains(markup, "item-completed-delete") {
						t.Errorf("%s completed-item delete control missing", label)
					}
				}
			}
		})
	}
}

func TestOnlineOfflineSectionActionHooksAndStateAttributes(t *testing.T) {
	section := paritySectionFixture{ID: 12, Name: "Produce & Pantry", SortMode: "manual", Items: []parityItemFixture{
		{ID: 27, SectionID: 12, Name: "Apples", Quantity: 2},
		{ID: 28, SectionID: 12, Name: "Milk", Completed: true},
	}}
	page := parityPageFixture{Section: section, Sections: []paritySectionFixture{section}, ShowCompleted: true}
	online := renderParityTemplate(t, "partials/section", page)
	offline := parityRenderOfflineSection(t, section, true)

	for _, attr := range []string{"id", "data-section-id", "data-sort-mode"} {
		if got, want := semanticAttribute(t, online, attr), semanticAttribute(t, offline, attr); got != want {
			t.Errorf("section %s differs: online=%q offline=%q", attr, got, want)
		}
	}
	for _, hook := range []string{"toggleAllItems(", "submitQuickAdd(", "openQuickAdd(", "closeQuickAdd(", "crudUpdateSection("} {
		if !strings.Contains(online, hook) || !strings.Contains(offline, hook) {
			t.Errorf("section action hook %q missing (online=%t offline=%t)", hook, strings.Contains(online, hook), strings.Contains(offline, hook))
		}
	}
	if got, want := semanticTextAfterMarker(t, online, "section-counter"), semanticTextAfterMarker(t, offline, "section-counter"); got != want {
		t.Errorf("section counter differs: online=%q offline=%q", got, want)
	}
	if got, want := semanticTextAfterMarker(t, online, "completed-count"), semanticTextAfterMarker(t, offline, "completed-count"); got != want {
		t.Errorf("completed count differs: online=%q offline=%q", got, want)
	}
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func itoa(value int) string {
	return strconv.Itoa(value)
}
