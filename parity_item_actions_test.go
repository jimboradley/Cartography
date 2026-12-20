package main

import (
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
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
			rendered := []struct{ label, markup string }{{"online", online}, {"offline", offline}}
			var roots, checkboxes, mobileActions []parityTag
			for _, view := range rendered {
				root, ok := parityFindTag(view.markup, func(tag parityTag) bool { return tag.attrs["id"] == "item-"+strconv.Itoa(item.ID) })
				if !ok { t.Fatalf("%s item root missing", view.label) }
				roots = append(roots, root)
				expected := map[string]string{
					"id": "item-"+strconv.Itoa(item.ID),
					"data-item-id": strconv.Itoa(item.ID),
					"data-section-id": strconv.Itoa(item.SectionID),
					"data-completed": parityBoolString(item.Completed),
					"data-sort-order": strconv.Itoa(item.SortOrder),
					"data-sort-name": item.Name,
				}
				for attr, want := range expected {
					if got := parityRequiredAttr(t, root, attr); got != want {
						t.Errorf("%s root %s = %q, want %q", view.label, attr, got, want)
					}
				}
				checkbox, ok := parityFindTag(view.markup, func(tag parityTag) bool {
					return tag.attrs["role"] == "checkbox" && tag.attrs["aria-label"] == item.Name
				})
				if !ok { t.Fatalf("%s checkbox missing", view.label) }
				checkboxes = append(checkboxes, checkbox)
				if got, want := parityRequiredAttr(t, checkbox, "aria-checked"), parityBoolString(item.Completed); got != want {
					t.Errorf("%s aria-checked = %q, want %q", view.label, got, want)
				}
				mobile, ok := parityFindTag(view.markup, func(tag parityTag) bool {
					return tag.attrs["data-item-id"] == strconv.Itoa(item.ID) && strings.Contains(tag.attrs["class"], "md:hidden") && tag.attrs["@click"] != ""
				})
				if !ok { t.Fatalf("%s mobile action control missing", view.label) }
				mobileActions = append(mobileActions, mobile)
			}
			for _, attr := range []string{"id", "data-item-id", "data-section-id", "data-completed", "data-sort-order", "data-sort-name"} {
				if roots[0].attrs[attr] != roots[1].attrs[attr] {
					t.Errorf("root %s differs: online=%q offline=%q", attr, roots[0].attrs[attr], roots[1].attrs[attr])
				}
			}
			if got, want := checkboxes[0].attrs["@click"], checkboxes[1].attrs["@click"]; got != want {
				t.Errorf("checkbox action differs: online=%q offline=%q", got, want)
			}
			for _, mobile := range mobileActions {
				if !strings.Contains(mobile.attrs["@click"], "open-mobile-action") {
					t.Errorf("mobile action does not dispatch open-mobile-action: %q", mobile.attrs["@click"])
				}
			}
			// Verify state-changing controls are actually wired to their handlers.
			for _, action := range []struct {
				name string
				selector func(parityTag) bool
				contains string
			}{
				{"uncertain", func(tag parityTag) bool { return strings.Contains(tag.attrs["@click"], "toggleUncertainFetch") }, "toggleUncertainFetch"},
				{"edit", func(tag parityTag) bool { return tag.attrs["data-item-id"] == strconv.Itoa(item.ID) && strings.Contains(tag.attrs["@click"], "editItem") }, "editItem"},
				{"move", func(tag parityTag) bool { return strings.Contains(tag.attrs["@click"], "moveItemDesktop") }, "moveItemDesktop"},
				{"delete", func(tag parityTag) bool { return strings.Contains(tag.attrs["@click"], "deleteItemDirect") }, "deleteItemDirect"},
			} {
				for _, view := range rendered {
					tag, ok := parityFindTag(view.markup, action.selector)
					if !ok || !strings.Contains(tag.attrs["@click"], action.contains) {
						t.Errorf("%s %s control is missing or not wired to %s", view.label, action.name, action.contains)
					}
				}
			}
			for _, attr := range []string{"data-item-name", "data-item-description", "data-item-quantity", "data-section-id", "data-uncertain"} {
				if got, want := parityRequiredAttr(t, mobileActions[0], attr), parityRequiredAttr(t, mobileActions[1], attr); got != want {
					t.Errorf("mobile action %s differs: online=%q offline=%q", attr, got, want)
				}
			}
			if item.Completed {
				for _, view := range rendered {
					if _, ok := parityFindTag(view.markup, func(tag parityTag) bool { return strings.Contains(tag.attrs["class"], "item-completed-delete") && tag.attrs["@click"] != "" }); !ok {
						t.Errorf("%s completed-item delete control missing or unwired", view.label)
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
	for _, view := range []struct{ label, markup string }{{"online", online}, {"offline", offline}} {
		root, ok := parityFindTag(view.markup, func(tag parityTag) bool { return tag.attrs["id"] == "section-12" })
		if !ok { t.Fatalf("%s section root missing", view.label) }
		for attr, want := range map[string]string{"id":"section-12", "data-section-id":"12", "data-sort-mode":"manual"} {
			if got := parityRequiredAttr(t, root, attr); got != want { t.Errorf("%s section %s = %q, want %q", view.label, attr, got, want) }
		}
	}
	for _, action := range []struct{ name string; selector func(parityTag) bool; attr string }{
		{"toggle-all", func(tag parityTag) bool { return tag.attrs["data-section-action"] == "toggle-all" }, "@click"},
		{"edit", func(tag parityTag) bool { return tag.attrs["data-section-action"] == "edit" }, "@click"},
		{"quick-add", func(tag parityTag) bool { return tag.attrs["data-section-action"] == "quick-add" }, "@click"},
	} {
		var expressions []string
		for _, view := range []struct{ label, markup string }{{"online", online}, {"offline", offline}} {
			tag, ok := parityFindTag(view.markup, action.selector)
			if !ok { t.Errorf("%s %s control missing", view.label, action.name); continue }
			expression := tag.attrs[action.attr]
			if expression == "" { t.Errorf("%s %s control has no %s handler", view.label, action.name, action.attr) }
			expressions = append(expressions, expression)
		}
		if len(expressions) == 2 && expressions[0] != expressions[1] {
			t.Errorf("%s action wiring differs: online=%q offline=%q", action.name, expressions[0], expressions[1])
		}
	}
	quickAdd := make([]string, 0, 2)
	for _, view := range []struct{ label, markup string }{{"online", online}, {"offline", offline}} {
		form, ok := parityFindTag(view.markup, func(tag parityTag) bool {
			return tag.attrs["@submit.prevent"] == "submitQuickAdd(12)"
		})
		if !ok { t.Errorf("%s quick-add form is missing or incorrectly wired", view.label) } else { quickAdd = append(quickAdd, form.attrs["@submit.prevent"]) }
	}
	if len(quickAdd) == 2 && quickAdd[0] != quickAdd[1] {
		t.Errorf("quick-add wiring differs: online=%q offline=%q", quickAdd[0], quickAdd[1])
	}
	if got, want := semanticTextAfterMarker(t, online, "section-counter"), semanticTextAfterMarker(t, offline, "section-counter"); got != want {
		t.Errorf("section counter differs: online=%q offline=%q", got, want)
	}
	if got, want := semanticTextAfterMarker(t, online, "completed-count"), semanticTextAfterMarker(t, offline, "completed-count"); got != want {
		t.Errorf("completed count differs: online=%q offline=%q", got, want)
	}
}

func parityBoolString(value bool) string {
	return strconv.FormatBool(value)
}
