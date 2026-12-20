package main

import (
	"bytes"
	"encoding/json"
	"html"
	"os/exec"
	"html/template"
	"strings"
	"testing"
)

type parityItemFixture struct {
	ID          int
	SectionID   int
	Completed   bool
	SortOrder   int
	Name        string
	Uncertain   bool
	Quantity    int
	Description string
}

type paritySectionFixture struct {
	ID       int
	Name     string
	SortMode string
	Items    []parityItemFixture
}

type parityPageFixture struct {
	Section       paritySectionFixture
	Sections      []paritySectionFixture
	ShowCompleted bool
}

func parityTemplateFuncs() template.FuncMap {
	return template.FuncMap{
		"dict": func(values ...any) map[string]any {
			result := make(map[string]any, len(values)/2)
			for i := 0; i+1 < len(values); i += 2 {
				result[values[i].(string)] = values[i+1]
			}
			return result
		},
		"add": func(a, b int) int { return a + b },
		"mul": func(a, b int) int { return a * b },
		"div": func(a, b int) int { return a / b },
		"js": func(value string) template.JS { return template.JS(template.JSEscapeString(value)) },
	}
}

func renderParityTemplate(t *testing.T, name string, data any) string {
	t.Helper()
	tmpl, err := template.New("parity").Funcs(parityTemplateFuncs()).ParseFiles(
		"templates/partials/item.html",
		"templates/partials/item_completed.html",
		"templates/partials/section.html",
	)
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
	var output bytes.Buffer
	if err := tmpl.ExecuteTemplate(&output, name, data); err != nil {
		t.Fatalf("render %s: %v", name, err)
	}
	return output.String()
}

func assertContains(t *testing.T, output, expected, message string) {
	t.Helper()
	if !strings.Contains(output, expected) {
		t.Fatalf("%s: expected output to contain %q", message, expected)
	}
}

func assertNotContains(t *testing.T, output, unexpected, message string) {
	t.Helper()
	if strings.Contains(output, unexpected) {
		t.Fatalf("%s: output unexpectedly contained %q", message, unexpected)
	}
}

func TestOnlineItemTemplateRendersStateAndAccessibleName(t *testing.T) {
	fixture := parityItemFixture{
		ID: 27, SectionID: 12, Name: "Apples & Pears", Description: "Granny Smith",
		Quantity: 2, SortOrder: 3,
	}
	output := renderParityTemplate(t, "partials/item", map[string]any{
		"Item": fixture, "Sections": []paritySectionFixture{{ID: 13, Name: "Dairy"}},
	})

	for _, expected := range []string{
		`id="item-27"`, `data-item-id="27"`, `data-section-id="12"`,
		`data-completed="false"`, `data-sort-order="3"`,
		`role="checkbox" aria-label="Apples &amp; Pears" aria-checked="false"`,
		">Apples &amp; Pears</p>", ">Granny Smith</p>", ">2x</span>",
		"toggleItem(27, 12)", "toggleUncertainFetch(27)", "editItem(",
		"moveItemDesktop(27, 12,", "open-mobile-action",
	} {
		assertContains(t, output, expected, "active item render")
	}
	assertContains(t, output, "border-2 border-stone-300", "unchecked visual state")
	assertNotContains(t, output, "bg-pink-400 flex items-center justify-center", "unchecked visual state")
}

func TestOnlineCompletedItemRendersCheckedStateAndDeleteControl(t *testing.T) {
	fixture := parityItemFixture{
		ID: 28, SectionID: 12, Name: "Milk", Completed: true,
		Quantity: 1, SortOrder: 4,
	}
	output := renderParityTemplate(t, "partials/item_completed", map[string]any{
		"Item": fixture, "Sections": []paritySectionFixture{},
	})
	assertContains(t, output, `data-completed="true"`, "completed item state")
	assertContains(t, output, `role="checkbox" aria-label="Milk" aria-checked="true"`, "completed checkbox state")
	assertContains(t, output, "bg-pink-400 flex items-center justify-center", "checked visual state")
	assertContains(t, output, "item-completed-delete", "completed item delete control")
}

func TestOnlineItemTemplateEscapesTextAndAttributeContexts(t *testing.T) {
	payload := `'"><img src=x onerror="alert(1)">&`
	fixture := parityItemFixture{
		ID: 27, SectionID: 12, Name: payload, Description: payload,
		Quantity: 2, SortOrder: 3,
	}
	output := renderParityTemplate(t, "partials/item", map[string]any{
		"Item": fixture, "Sections": []paritySectionFixture{},
	})

	assertNotContains(t, output, "<img", "user content must not create an element")
	assertContains(t, output, "&lt;img", "user content must be escaped")
	assertContains(t, output, "aria-label=", "accessible name attribute must render")
	assertContains(t, output, "&lt;img", "accessible name value must be escaped")
	assertContains(t, output, "data-item-name=", "action data attribute must render")
	assertContains(t, output, "item-name", "item text node must render")
}

func TestOnlineSectionTemplateRendersCountsGroupingAndVisibility(t *testing.T) {
	section := paritySectionFixture{
		ID: 12, Name: "Produce", SortMode: "manual",
		Items: []parityItemFixture{
			{ID: 27, SectionID: 12, Name: "Apples", Quantity: 2, SortOrder: 1},
			{ID: 28, SectionID: 12, Name: "Milk", Completed: true, SortOrder: 2},
		},
	}
	output := renderParityTemplate(t, "partials/section", parityPageFixture{
		Section: section, Sections: []paritySectionFixture{section}, ShowCompleted: true,
	})
	for _, expected := range []string{
		`id="section-12"`, `data-section-id="12"`, `data-sort-mode="manual"`,
		">Produce</h3>", ">1/2</span>", "class=\"divide-y divide-stone-100 dark:divide-stone-700 active-items",
		"class=\"divide-y divide-stone-100 dark:divide-stone-700 completed-items",
		`completed-count">1</span>`, "toggleAllItems(12)", "submitQuickAdd(12)",
		`id="item-27"`, `id="item-28"`,
	} {
		assertContains(t, output, expected, "section render")
	}
	activeIndex := strings.Index(output, "id=\"item-27\"")
	completedIndex := strings.Index(output, "id=\"item-28\"")
	if activeIndex < 0 || completedIndex < 0 || activeIndex > completedIndex {
		t.Fatal("active item must render before the completed-items container")
	}
}

func TestOnlineSectionTemplateOmitsCompletedWrapperWhenDisabled(t *testing.T) {
	section := paritySectionFixture{
		ID: 12, Name: "Produce", SortMode: "manual",
		Items: []parityItemFixture{
			{ID: 27, SectionID: 12, Name: "Milk", Completed: true},
		},
	}
	output := renderParityTemplate(t, "partials/section", parityPageFixture{
		Section: section, Sections: []paritySectionFixture{section}, ShowCompleted: false,
	})
	assertContains(t, output, `class="section-group hidden"`, "all-completed section hidden when bought items are disabled")
	assertNotContains(t, output, "completed-wrapper", "completed wrapper disabled")
	assertContains(t, output, `data-sort-mode="manual"`, "section sort mode")
}

func TestOnlineSectionTemplateEscapesSectionName(t *testing.T) {
	payload := `'"><img src=x onerror="alert(1)">&`
	section := paritySectionFixture{ID: 12, Name: payload, SortMode: "manual"}
	output := renderParityTemplate(t, "partials/section", parityPageFixture{
		Section: section, Sections: []paritySectionFixture{section}, ShowCompleted: true,
	})
	assertNotContains(t, output, "<img", "section name must not create an element")
	assertContains(t, output, "&lt;img", "section name must be HTML escaped")
	assertContains(t, output, "section-group", "section must still render")
}


// The semantic parity test renders the production Go templates and the
// production offline renderer from the same fixture, then compares user-facing
// state and action data rather than searching template source for expressions.
func TestOnlineAndOfflineRenderedItemSemanticsMatch(t *testing.T) {
	const nodeScript = `const v=require('./static/offline-view.js');
const s={id:12,list_id:4,name:'Produce',sort_order:0,sort_mode:'manual'};
const a={id:27,section_id:12,name:'Apples & Pears',description:'Granny Smith',quantity:2,completed:false,uncertain:true,sort_order:3};
const b={id:28,section_id:12,name:'Milk',description:'',quantity:1,completed:true,uncertain:false,sort_order:4};
console.log(JSON.stringify({item:v.item(a,[s]),completedItem:v.item(b,[s]),section:v.section(s,[a,b],[s],true,'manual')}));`
	command := exec.Command("node", "-e", nodeScript)
	output, err := command.Output()
	if err != nil {
		t.Fatalf("render offline fixture with Node: %v", err)
	}
	var offline struct { Item string; CompletedItem string; Section string }
	if err := json.Unmarshal(output, &offline); err != nil {
		t.Fatalf("decode offline fixture: %v", err)
	}

	section := paritySectionFixture{ID: 12, Name: "Produce", SortMode: "manual", Items: []parityItemFixture{
		{ID: 27, SectionID: 12, Name: "Apples & Pears", Description: "Granny Smith", Quantity: 2, SortOrder: 3, Uncertain: true},
		{ID: 28, SectionID: 12, Name: "Milk", Quantity: 1, SortOrder: 4, Completed: true},
	}}
	data := parityPageFixture{Section: section, Sections: []paritySectionFixture{section}, ShowCompleted: true}
	onlineItem := renderParityTemplate(t, "partials/item", map[string]any{"Item": section.Items[0], "Sections": data.Sections})
	onlineSection := renderParityTemplate(t, "partials/section", data)

	assertSameItemSemantics := func(label, online, offline string) {
		t.Helper()
		for _, attr := range []string{"id", "data-item-id", "data-section-id", "data-completed", "data-sort-order", "data-sort-name"} {
			if got, want := semanticAttribute(t, online, attr), semanticAttribute(t, offline, attr); got != want {
				t.Errorf("%s %s differs: online=%q offline=%q", label, attr, got, want)
			}
		}
		for _, attr := range []string{"aria-label", "aria-checked"} {
			if got, want := semanticAttributeInTag(t, online, "aria-checked", attr), semanticAttributeInTag(t, offline, "aria-checked", attr); got != want {
				t.Errorf("%s checkbox %s differs: online=%q offline=%q", label, attr, got, want)
			}
		}
		for _, attr := range []string{"data-item-id", "data-item-name", "data-item-description", "data-item-quantity", "data-section-id", "data-uncertain", ":aria-label"} {
			if got, want := semanticAttributeInTag(t, online, "open-mobile-action", attr), semanticAttributeInTag(t, offline, "open-mobile-action", attr); got != want {
				t.Errorf("%s mobile action %s differs: online=%q offline=%q", label, attr, got, want)
			}
		}
	}
	assertSameItemSemantics("active item", onlineItem, offline.Item)

	for _, markup := range []string{onlineSection, offline.Section} {
		activeStart := strings.Index(markup, "active-items")
		completedStart := strings.Index(markup, "completed-items")
		activeItem := strings.Index(markup, `id="item-27"`)
		completedItem := strings.Index(markup, `id="item-28"`)
		if activeStart < 0 || completedStart < 0 || activeItem < activeStart || activeItem > completedStart || completedItem < completedStart {
			t.Errorf("active/completed items are not grouped in their expected containers")
		}
	}
	for _, pair := range [][2]string{{onlineSection, offline.Section}} {
		if got, want := semanticTextAfterMarker(t, pair[0], "section-counter"), semanticTextAfterMarker(t, pair[1], "section-counter"); got != want || got != "1/2" {
			t.Errorf("section item count differs or is incorrect: online=%q offline=%q", got, want)
		}
		if got, want := semanticTextAfterMarker(t, pair[0], "completed-count"), semanticTextAfterMarker(t, pair[1], "completed-count"); got != want || got != "1" {
			t.Errorf("completed item count differs or is incorrect: online=%q offline=%q", got, want)
		}
	}
	completedItem := section.Items[1]
	onlineCompletedItem := renderParityTemplate(t, "partials/item", map[string]any{
		"Item": completedItem, "Sections": data.Sections,
	})
	assertSameItemSemantics("completed item", onlineCompletedItem, offline.CompletedItem)
	for _, markup := range []struct {
		label string
		value string
	}{{"online", onlineSection}, {"offline", offline.Section}} {
		if _, ok := parityFindTag(markup.value, func(tag parityTag) bool {
			return strings.Contains(tag.raw, `id="item-28"`)
		}); !ok {
			t.Errorf("%s section is missing completed item root id=\"item-28\"", markup.label)
		}
	}

	for _, attr := range []string{"id", "data-section-id", "data-sort-mode"} {
		if got, want := semanticAttribute(t, onlineSection, attr), semanticAttribute(t, offline.Section, attr); got != want {
			t.Errorf("section %s differs: online=%q offline=%q", attr, got, want)
		}
	}
	for _, fragment := range []string{"Apples &amp; Pears", "Granny Smith", "2x", "Milk", "1/2", "completed-count"} {
		if !strings.Contains(onlineSection, fragment) || !strings.Contains(offline.Section, fragment) {
			t.Errorf("section render missing shared semantic content %q (online=%t offline=%t)", fragment, strings.Contains(onlineSection, fragment), strings.Contains(offline.Section, fragment))
		}
	}
}

func semanticTagContaining(markup, marker string) string {
	tag, ok := parityFindTag(markup, func(tag parityTag) bool {
		return strings.Contains(tag.raw, marker)
	})
	if !ok {
		return ""
	}
	return tag.raw
}

func semanticAttribute(t *testing.T, markup, name string) string {
	t.Helper()
	return semanticAttributeInTag(t, markup, "", name)
}

func semanticAttributeInTag(t *testing.T, markup, marker, name string) string {
	t.Helper()
	var selected parityTag
	found := false
	if marker != "" {
		selected, found = parityFindTag(markup, func(tag parityTag) bool {
			return strings.Contains(tag.raw, marker)
		})
	} else {
		for _, tag := range parityTags(markup) {
			if _, ok := tag.attrs[name]; ok {
				selected, found = tag, true
				break
			}
		}
	}
	if !found {
		t.Fatalf("could not find tag containing marker %q", marker)
	}
	value, ok := selected.attrs[name]
	if !ok {
		t.Fatalf("could not find attribute %s in tag %q", name, selected.raw)
	}
	return value
}


func TestOnlineItemEscapesExactAttributeValues(t *testing.T) {
	payload := `'"><img src=x onerror="alert(1)">&`
	fixture := parityItemFixture{ID: 27, SectionID: 12, Name: payload, Description: payload}
	output := renderParityTemplate(t, "partials/item", map[string]any{
		"Item": fixture, "Sections": []paritySectionFixture{},
	})
	escaped := html.EscapeString(payload)
	for _, expected := range []string{
		`aria-label="` + escaped + `"`,
		`data-item-name="` + escaped + `"`,
		`data-item-description="` + escaped + `"`,
		`>` + escaped + `</p>`,
	} {
		assertContains(t, output, expected, "exact escaped user value")
	}
	assertNotContains(t, output, "<img", "escaped user value must not inject an element")
}

func semanticTextAfterMarker(t *testing.T, markup, marker string) string {
	t.Helper()
	index := strings.Index(markup, marker)
	if index < 0 { t.Fatalf("could not find text marker %q", marker) }
	rest := markup[index:]
	open := strings.Index(rest, ">")
	if open < 0 { t.Fatalf("could not find opening tag for %q", marker) }
	end := strings.Index(rest[open+1:], "</span>")
	if end < 0 { t.Fatalf("could not find closing span for %q", marker) }
	return html.UnescapeString(strings.TrimSpace(rest[open+1:open+1+end]))
}


func TestOnlineOfflineSectionControlsAndVisibilityParity(t *testing.T) {
	type scenario struct {
		name string
		items []parityItemFixture
		showCompleted bool
	}
	scenarios := []scenario{
		{name: "mixed items with completed visible", showCompleted: true, items: []parityItemFixture{
			{ID: 27, SectionID: 12, Name: "Apples", Quantity: 2, SortOrder: 1},
			{ID: 28, SectionID: 12, Name: "Milk", Completed: true, SortOrder: 2},
		}},
		{name: "all completed with completed visible", showCompleted: true, items: []parityItemFixture{
			{ID: 28, SectionID: 12, Name: "Milk", Completed: true, SortOrder: 2},
		}},
		{name: "all completed with completed hidden", showCompleted: false, items: []parityItemFixture{
			{ID: 28, SectionID: 12, Name: "Milk", Completed: true, SortOrder: 2},
		}},
		{name: "empty section", showCompleted: true, items: []parityItemFixture{}},
	}

	const nodeScript = "const v=require('./static/offline-view.js'); const x=JSON.parse(process.argv[1]); console.log(v.section(x.section,x.items,x.sections,x.showCompleted,x.mode));"
	normalize := func(value string) string {
		return strings.Join(strings.Fields(html.UnescapeString(value)), "")
	}
	for _, testCase := range scenarios {
		t.Run(testCase.name, func(t *testing.T) {
			section := paritySectionFixture{ID: 12, Name: "Produce", SortMode: "manual", Items: testCase.items}
			page := parityPageFixture{Section: section, Sections: []paritySectionFixture{section}, ShowCompleted: testCase.showCompleted}
			online := renderParityTemplate(t, "partials/section", page)

			offlineItems := make([]map[string]any, 0, len(testCase.items))
			for _, item := range testCase.items {
				offlineItems = append(offlineItems, map[string]any{
					"id": item.ID, "section_id": item.SectionID, "name": item.Name,
					"description": item.Description, "quantity": item.Quantity,
					"completed": item.Completed, "uncertain": item.Uncertain, "sort_order": item.SortOrder,
				})
			}
			input, err := json.Marshal(map[string]any{
				"section": map[string]any{"id": 12, "name": "Produce", "sort_order": 0, "sort_mode": "manual"},
				"items": offlineItems,
				"sections": []map[string]any{{"id": 12, "list_id": 4, "name": "Produce", "sort_order": 0, "sort_mode": "manual"}},
				"showCompleted": testCase.showCompleted, "mode": "manual",
			})
			if err != nil { t.Fatalf("marshal offline fixture: %v", err) }
			command := exec.Command("node", "-e", nodeScript, string(input))
			output, err := command.Output()
			if err != nil { t.Fatalf("render offline section with Node: %v", err) }
			offline := string(output)

			for _, markup := range []string{online, offline} {
				root := semanticTagContaining(markup, "id=\"section-12\"")
				if root == "" { t.Fatal("section root is missing") }
				if got := semanticAttributeInTag(t, root, "", "data-section-id"); got != "12" { t.Errorf("section ID = %q", got) }
				if got := semanticAttributeInTag(t, root, "", "data-sort-mode"); got != "manual" { t.Errorf("sort mode = %q", got) }
			}
			onlineRoot := semanticTagContaining(online, "id=\"section-12\"")
			offlineRoot := semanticTagContaining(offline, "id=\"section-12\"")
			onlineHidden := strings.Contains(" "+semanticAttributeInTag(t, onlineRoot, "", "class")+" ", " hidden ")
			offlineHidden := strings.Contains(" "+semanticAttributeInTag(t, offlineRoot, "", "class")+" ", " hidden ")
			if onlineHidden != offlineHidden { t.Errorf("section hidden state differs: online=%t offline=%t", onlineHidden, offlineHidden) }

			completedCount := 0
			for _, item := range testCase.items { if item.Completed { completedCount++ } }
			wantCompletedVisible := testCase.showCompleted && completedCount > 0
			for label, markup := range map[string]string{"online": online, "offline": offline} {
				wrapper := semanticTagContaining(markup, "completed-wrapper")
				gotVisible := wrapper != "" &&
					!strings.Contains(" "+semanticAttributeInTag(t, wrapper, "", "class")+" ", " hidden ") &&
					!strings.Contains(wrapper, `style="display:none"`)
				if gotVisible != wantCompletedVisible {
					t.Errorf("%s completed-items visibility = %t, want %t", label, gotVisible, wantCompletedVisible)
				}
			}

			wantToggle := len(testCase.items) > 0
			for label, markup := range map[string]string{"online": online, "offline": offline} {
				tag := semanticTagContaining(markup, "toggleAllItems")
				if (tag != "") != wantToggle { t.Errorf("%s toggle-all presence = %t, want %t", label, tag != "", wantToggle) }
			}
			if wantToggle {
				for _, pair := range [][2]string{{"online", online}, {"offline", offline}} {
					got := normalize(semanticAttributeInTag(t, pair[1], "toggleAllItems", "@click"))
					if !strings.Contains(got, "toggleAllItems(12)") { t.Errorf("%s toggle-all action has wrong target: %q", pair[0], got) }
				}
				for _, labelAndMarkup := range [][2]string{{"online", online}, {"offline", offline}} {
					got := semanticAttributeInTag(t, labelAndMarkup[1], "toggleAllItems", ":aria-label")
					want := "t('items.check_all')"
					if completedCount == len(testCase.items) { want = "t('items.uncheck_all')" }
					if got != want { t.Errorf("%s toggle-all accessible name = %q, want %q", labelAndMarkup[0], got, want) }
				}
			}

			for _, markerAndAttribute := range [][2]string{{"data-section-action=\"edit\"", ":aria-label"}, {"data-section-action=\"quick-add\"", ":aria-label"}} {
				onlineName := semanticAttributeInTag(t, online, markerAndAttribute[0], markerAndAttribute[1])
				offlineName := semanticAttributeInTag(t, offline, markerAndAttribute[0], markerAndAttribute[1])
				if onlineName == "" || onlineName != offlineName {
					t.Errorf("%s accessible name differs: online=%q offline=%q", markerAndAttribute[0], onlineName, offlineName)
				}
			}
			// Section edit controls must invoke the corresponding edit workflow,
			// not merely expose a matching accessible label.
			onlineEditSection := normalize(semanticAttributeInTag(t, online, `data-section-action="edit"`, "@click"))
			offlineEditSection := normalize(semanticAttributeInTag(t, offline, `data-section-action="edit"`, "@click"))
			wantOnlineEditSection := "editingSection=true;editSectionName='Produce';$nextTick(()=>$refs.sectionInput12.focus())"
			wantOfflineEditSection := "editing=true;$nextTick(()=>$refs.sectionName.focus())"
			if onlineEditSection != wantOnlineEditSection {
				t.Errorf("online section edit action = %q, want exact handler %q", onlineEditSection, wantOnlineEditSection)
			}
			if offlineEditSection != wantOfflineEditSection {
				t.Errorf("offline section edit action = %q, want exact handler %q", offlineEditSection, wantOfflineEditSection)
			}
			if wantToggle {
				onlineToggle := normalize(semanticAttributeInTag(t, online, `data-section-action="toggle-all"`, "@click"))
				offlineToggle := normalize(semanticAttributeInTag(t, offline, `data-section-action="toggle-all"`, "@click"))
				if !strings.Contains(onlineToggle, "toggleAllItems(12)") || !strings.Contains(offlineToggle, "toggleAllItems(12)") {
					t.Errorf("section toggle-all target differs: online=%q offline=%q", onlineToggle, offlineToggle)
				}
			} else {
				for label, markup := range map[string]string{"online": online, "offline": offline} {
					if tag := semanticTagContaining(markup, `data-section-action="toggle-all"`); tag != "" {
						t.Errorf("%s empty section unexpectedly renders toggle-all control: %s", label, tag)
					}
				}
			}

			onlineQuickAdd := normalize(semanticAttributeInTag(t, online, "quickAddSectionId", "@click"))
			offlineQuickAdd := normalize(semanticAttributeInTag(t, offline, "quickAddSectionId", "@click"))
			if !strings.Contains(onlineQuickAdd, "openQuickAdd(12)") || !strings.Contains(offlineQuickAdd, "openQuickAdd(12)") {
				t.Errorf("quick-add action does not target section 12: online=%q offline=%q", onlineQuickAdd, offlineQuickAdd)
			}
			onlineSubmit := normalize(semanticAttributeInTag(t, online, "submitQuickAdd", "@submit.prevent"))
			offlineSubmit := normalize(semanticAttributeInTag(t, offline, "submitQuickAdd", "@submit.prevent"))
			if !strings.Contains(onlineSubmit, "submitQuickAdd(12)") || !strings.Contains(offlineSubmit, "submitQuickAdd(12)") {
				t.Errorf("quick-add submit target differs: online=%q offline=%q", onlineSubmit, offlineSubmit)
			}

			if testCase.showCompleted {
				onlineExpanded := semanticAttributeInTag(t, online, ":aria-expanded", ":aria-expanded")
				offlineExpanded := semanticAttributeInTag(t, offline, ":aria-expanded", ":aria-expanded")
				if normalize(onlineExpanded) != normalize(offlineExpanded) ||
					!strings.Contains(onlineExpanded, "searchRevealsBought") ||
					!strings.Contains(onlineExpanded, "searchCollapsed") {
					t.Errorf("completed disclosure accessibility state differs: online=%q offline=%q", onlineExpanded, offlineExpanded)
				}
			}
		})
	}
}


func TestOnlineOfflineItemDesktopActionsMatch(t *testing.T) {
	item := parityItemFixture{ID: 27, SectionID: 12, Name: "Apples", Description: "Granny Smith", Quantity: 2, Uncertain: true, SortOrder: 3}
	sections := []paritySectionFixture{{ID: 12, Name: "Produce", SortMode: "manual"}, {ID: 13, Name: "Dairy", SortMode: "manual"}}
	online := renderParityTemplate(t, "partials/item", map[string]any{"Item": item, "Sections": sections})
	input, err := json.Marshal(map[string]any{
		"item": map[string]any{"id": item.ID, "section_id": item.SectionID, "name": item.Name, "description": item.Description, "quantity": item.Quantity, "completed": item.Completed, "uncertain": item.Uncertain, "sort_order": item.SortOrder},
		"sections": []map[string]any{{"id": 12, "name": "Produce", "sort_order": 0, "sort_mode": "manual"}, {"id": 13, "name": "Dairy", "sort_order": 1, "sort_mode": "manual"}},
	})
	if err != nil { t.Fatalf("marshal item fixture: %v", err) }
	const nodeScript = "const v=require('./static/offline-view.js'); const x=JSON.parse(process.argv[1]); console.log(v.item(x.item,x.sections));"
	output, err := exec.Command("node", "-e", nodeScript, string(input)).Output()
	if err != nil { t.Fatalf("render offline item with Node: %v", err) }
	offline := string(output)
	normalize := func(value string) string { return strings.Join(strings.Fields(html.UnescapeString(value)), "") }

	assertHandler := func(label, markup, marker, want string) {
		t.Helper()
		got := normalize(semanticAttributeInTag(t, markup, marker, "@click"))
		if got != want { t.Errorf("%s handler mismatch: got %q, want %q", label, got, want) }
	}
	for label, markup := range map[string]string{"online": online, "offline": offline} {
		assertHandler(label+" uncertainty", markup, "toggleUncertainFetch", "$data.toggleUncertainFetch(27)")
		assertHandler(label+" move", markup, "moveItemDesktop", "open=false;$data.moveItemDesktop(27,12,13)")
	}
	assertHandler("online delete", online, "deleteItemDirect", "if(confirm(t('confirm.delete_item',{name:'Apples'}))){$data.deleteItemDirect(27,12)}")
	assertHandler("offline delete", offline, "deleteItemDirect", "if(confirm(t('confirm.delete_item',{name:$el.dataset.itemName})))$data.deleteItemDirect(27,12)")

	// Assert the complete ordered edit payload, not merely the presence of
	// dataset references. This catches swapped or omitted object properties.
	assertHandler("online edit", online, "editItem", "$data.editItem({id:parseInt($el.dataset.itemId),name:$el.dataset.itemName,description:$el.dataset.itemDescription||'',quantity:parseInt($el.dataset.itemQuantity)||0})")
	assertHandler("offline edit", offline, "editItem", "$data.editItem({id:parseInt($el.dataset.itemId,10),name:$el.dataset.itemName,description:$el.dataset.itemDescription||'',quantity:parseInt($el.dataset.itemQuantity,10)||0})")
	for _, markup := range []string{online, offline} {
		for attr, want := range map[string]string{"data-item-id":"27","data-item-name":"Apples","data-item-description":"Granny Smith","data-item-quantity":"2"} {
			if got := semanticAttributeInTag(t, markup, "editItem", attr); got != want { t.Errorf("edit payload %s = %q, want %q", attr, got, want) }
		}
	}
}
