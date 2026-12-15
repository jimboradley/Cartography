package main

import (
	"bytes"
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
