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

// parityItemRootMarkup returns only the target item's root element and its descendants.
// Restricting subsequent control lookups to this fragment prevents unrelated controls
// elsewhere on the page from satisfying an item-action assertion.
func parityItemRootMarkup(markup string, itemID int) (string, bool) {
	needle := `id="item-` + strconv.Itoa(itemID) + `"`
	idAt := strings.Index(markup, needle)
	if idAt < 0 {
		return "", false
	}
	start := strings.LastIndex(markup[:idAt], "<div")
	if start < 0 {
		return "", false
	}
	depth, pos := 0, start
	for pos < len(markup) {
		nextOpen := strings.Index(markup[pos:], "<div")
		nextClose := strings.Index(markup[pos:], "</div")
		if nextClose < 0 {
			return "", false
		}
		if nextOpen >= 0 && nextOpen < nextClose {
			depth++
			pos += nextOpen + len("<div")
			continue
		}
		depth--
		pos += nextClose + len("</div")
		if depth == 0 {
			end := strings.Index(markup[pos:], ">")
			if end < 0 {
				return "", false
			}
			return markup[start : pos+end+1], true
		}
	}
	return "", false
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
			for i := range rendered {
				itemMarkup, ok := parityItemRootMarkup(rendered[i].markup, item.ID)
				if !ok {
					t.Fatalf("%s item root could not be isolated", rendered[i].label)
				}
				rendered[i].markup = itemMarkup
			}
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
			if got, want := parityNormalizeAction(checkboxes[0].attrs["@click"]), parityNormalizeAction(checkboxes[1].attrs["@click"]); got != want {
				t.Errorf("checkbox action differs: online=%q offline=%q", checkboxes[0].attrs["@click"], checkboxes[1].attrs["@click"])
			}
			for _, mobile := range mobileActions {
				if !strings.Contains(mobile.attrs["@click"], "open-mobile-action") {
					t.Errorf("mobile action does not dispatch open-mobile-action: %q", mobile.attrs["@click"])
				}
			}
			// Match each action to its specific control and assert its target IDs.
			itemID, sectionID := strconv.Itoa(item.ID), strconv.Itoa(item.SectionID)
			checks := []struct {
				name string
				selector func(parityTag) bool
				want string
			}{
				{"uncertain", func(tag parityTag) bool { return strings.Contains(tag.attrs["@click"], "toggleUncertainFetch("+itemID+")") }, "toggleUncertainFetch(" + itemID + ")"},
				{"edit", func(tag parityTag) bool { return tag.attrs["data-item-id"] == itemID && strings.Contains(tag.attrs["@click"], "editItem") }, "parseInt($el.dataset.itemId)"},
				{"move", func(tag parityTag) bool { return strings.Contains(tag.attrs["@click"], "moveItemDesktop("+itemID) }, "moveItemDesktop(" + itemID + "," + sectionID + ","},
				{"delete", func(tag parityTag) bool { return strings.Contains(tag.attrs["@click"], "deleteItemDirect("+itemID) }, "deleteItemDirect(" + itemID + "," + sectionID + ")"},
			}
			for _, check := range checks {
				var expressions []string
				for _, view := range rendered {
					tag, ok := parityFindTag(view.markup, check.selector)
					if !ok {
						t.Errorf("%s %s control for item %d missing", view.label, check.name, item.ID)
						continue
					}
					expression := tag.attrs["@click"]
					normalized := strings.ReplaceAll(expression, " ", "")
					if !strings.Contains(normalized, strings.ReplaceAll(check.want, " ", "")) {
						t.Errorf("%s %s handler = %q, want target %q", view.label, check.name, expression, check.want)
					}
					expressions = append(expressions, expression)
				}
				if len(expressions) == 2 {
					name := map[string]string{"uncertain":"toggleUncertainFetch", "edit":"editItem", "move":"moveItemDesktop", "delete":"deleteItemDirect"}[check.name]
					if parityActionCall(expressions[0], name) != parityActionCall(expressions[1], name) {
						t.Errorf("%s action target differs: online=%q offline=%q", check.name, expressions[0], expressions[1])
					}
				}
			}
			for _, attr := range []string{"data-item-name", "data-item-description", "data-item-quantity", "data-section-id", "data-uncertain"} {
				if got, want := parityRequiredAttr(t, mobileActions[0], attr), parityRequiredAttr(t, mobileActions[1], attr); got != want {
					t.Errorf("mobile action %s differs: online=%q offline=%q", attr, got, want)
				}
			}
			if got, want := parityRequiredAttr(t, mobileActions[0], "data-uncertain"), parityBoolString(item.Uncertain); got != want {
				t.Errorf("online mobile action data-uncertain = %q, want fixture value %q", got, want)
			}
			if got, want := parityRequiredAttr(t, mobileActions[1], "data-uncertain"), parityBoolString(item.Uncertain); got != want {
				t.Errorf("offline mobile action data-uncertain = %q, want fixture value %q", got, want)
			}
			if item.Completed {
				var deleteExpressions []string
				for _, view := range rendered {
					tag, ok := parityFindTag(view.markup, func(tag parityTag) bool {
						return strings.Contains(tag.attrs["class"], "item-completed-delete")
					})
					if !ok {
						t.Errorf("%s completed-item delete control missing", view.label)
						continue
					}
					expression := tag.attrs["@click"]
					normalized := strings.ReplaceAll(expression, " ", "")
					if !strings.Contains(normalized, "deleteItemDirect("+itemID+","+sectionID+")") {
						t.Errorf("%s completed-item delete targets wrong item/section: %q", view.label, expression)
					}
					deleteExpressions = append(deleteExpressions, expression)
				}
				if len(deleteExpressions) == 2 {
					if parityActionCall(deleteExpressions[0], "deleteItemDirect") != parityActionCall(deleteExpressions[1], "deleteItemDirect") {
						t.Errorf("completed-item delete target differs: online=%q offline=%q", deleteExpressions[0], deleteExpressions[1])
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
	for _, action := range []struct {
		name, expected string
		selector func(parityTag) bool
	}{
		{"toggle-all", "toggleAllItems(12)", func(tag parityTag) bool { return tag.attrs["data-section-action"] == "toggle-all" }},
		{"edit", "editingSection = true", func(tag parityTag) bool { return tag.attrs["data-section-action"] == "edit" }},
		{"quick-add", "openQuickAdd(12)", func(tag parityTag) bool { return tag.attrs["data-section-action"] == "quick-add" }},
	} {
		var expressions []string
		for _, view := range []struct{ label, markup string }{{"online", online}, {"offline", offline}} {
			tag, ok := parityFindTag(view.markup, action.selector)
			if !ok { t.Errorf("%s %s control missing", view.label, action.name); continue }
			expression := tag.attrs["@click"]
			normalized := strings.ReplaceAll(expression, " ", "")
			valid := strings.Contains(normalized, strings.ReplaceAll(action.expected, " ", ""))
			if action.name == "edit" {
				if view.label == "online" {
					valid = strings.Contains(normalized, "editingSection=true") &&
						// html/template applies JavaScript-context escaping to string literals,
						// so the ampersand may be emitted as \\u0026.
						editName := strings.Contains(normalized, "editSectionName='Produce&Pantry'") ||
						    strings.Contains(normalized, "editSectionName='Produce\\u0026Pantry'")
						valid = strings.Contains(normalized, "editingSection=true") &&
						    editName &&
						    strings.Contains(normalized, "$refs.sectionInput12.focus()")
					valid = strings.Contains(normalized, "editing=true") &&
						strings.Contains(normalized, "$refs.sectionName.focus()")
				}
			}
			if !valid {
				t.Errorf("%s %s control has wrong handler %q; want expected state transition %q", view.label, action.name, expression, action.expected)
			}
			expressions = append(expressions, expression)
		}
		if len(expressions) == 2 {
			if action.name == "edit" {
				// The renderers use different local state names, but both must expose
				// an editable input in this section and focus that exact input.
				for _, view := range []struct{ label, markup string }{{"online", online}, {"offline", offline}} {
					wantModel := "editSectionName"
					if view.label == "offline" { wantModel = "editName" }
					_, ok := parityFindTag(view.markup, func(tag parityTag) bool {
						return tag.name == "input" && tag.attrs["x-model"] == wantModel
					})
					if !ok {
						t.Errorf("%s section edit input bound to %q missing", view.label, wantModel)
					}
				}
			} else if parityNormalizeAction(expressions[0]) != parityNormalizeAction(expressions[1]) {
				t.Errorf("%s action wiring differs: online=%q offline=%q", action.name, expressions[0], expressions[1])
			}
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
	if got, want := semanticTextAfterMarker(t, online, "section-counter"), "1/2"; got != want {
		t.Errorf("online section counter = %q, want fixture-derived count %q", got, want)
	}
	if got, want := semanticTextAfterMarker(t, offline, "section-counter"), "1/2"; got != want {
		t.Errorf("offline section counter = %q, want fixture-derived count %q", got, want)
	}
	if got, want := semanticTextAfterMarker(t, online, "completed-count"), "1"; got != want {
		t.Errorf("online completed count = %q, want fixture-derived count %q", got, want)
	}
	if got, want := semanticTextAfterMarker(t, offline, "completed-count"), "1"; got != want {
		t.Errorf("offline completed count = %q, want fixture-derived count %q", got, want)
	}
}

func parityBoolString(value bool) string {
	return strconv.FormatBool(value)
}


// parityNormalizeAction removes formatting-only differences between template renderers.
func parityNormalizeAction(value string) string {
	value = strings.Join(strings.Fields(value), "")
	value = strings.ReplaceAll(value, "$data.", "")
	value = strings.ReplaceAll(value, ",10)", ")")
	return value
}

// parityActionCall extracts a named JavaScript call, including its balanced argument list.
// Comparing calls rather than whole event expressions permits equivalent confirmation UI
// and formatting differences while still checking the actual mutation target.
func parityActionCall(expression, name string) string {
	needle := name + "("
	start := strings.Index(expression, needle)
	if start < 0 {
		return ""
	}
	start += len(name)
	depth := 0
	for i := start; i < len(expression); i++ {
		switch expression[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return parityNormalizeAction(expression[start : i+1])
			}
		}
	}
	return ""
}
