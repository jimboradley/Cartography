package main

import (
	"bytes"
	"encoding/json"
	"html"
	"os/exec"
	"regexp"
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
		"Item": fixture, "Sections": []paritySectionFixture{},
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
console.log(JSON.stringify({item:v.item(a,[s]),section:v.section(s,[a,b],[s],true,'manual')}));`
	command := exec.Command("node", "-e", nodeScript)
	output, err := command.Output()
	if err != nil {
		t.Fatalf("render offline fixture with Node: %v", err)
	}
	var offline struct { Item string; Section string }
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
	assertSameItemSemantics("active item in section", onlineSection, offline.Section)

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
	completedOnline := onlineSection[strings.Index(onlineSection, `id="item-28"`):]
	completedOffline := offline.Section[strings.Index(offline.Section, `id="item-28"`):]
	assertSameItemSemantics("completed item in section", completedOnline, completedOffline)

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

var semanticTagPattern = regexp.MustCompile(`(?s)<[^>]*>`)

func semanticTagContaining(markup, marker string) string {
	for _, tag := range semanticTagPattern.FindAllString(markup, -1) {
		if strings.Contains(tag, marker) { return tag }
	}
	return ""
}

func semanticAttribute(t *testing.T, markup, name string) string {
	t.Helper()
	return semanticAttributeInTag(t, markup, "", name)
}

func semanticAttributeInTag(t *testing.T, markup, marker, name string) string {
	t.Helper()
	tag := markup
	if marker != "" { tag = semanticTagContaining(markup, marker) }
	if tag == "" { t.Fatalf("could not find tag containing %q", marker) }
	pattern := regexp.MustCompile(regexp.QuoteMeta(name) + `="([^"]*)"`)
	match := pattern.FindStringSubmatch(tag)
	if len(match) != 2 { t.Fatalf("could not find %s in tag %q", name, tag) }
	return html.UnescapeString(match[1])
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
