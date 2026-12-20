package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// parityDivInner returns the contents of the first div whose class attribute
// contains className. It balances nested div elements and ignores comments and
// quoted '>' characters; the rendered parity fragments do not contain raw-text
// script/style elements.
func parityDivInner(markup, className string) (string, bool) {
	var opening parityTag
	found := false
	for _, tag := range parityTags(markup) {
		if tag.name != "div" || !strings.Contains(" "+tag.attrs["class"]+" ", " "+className+" ") {
			continue
		}
		opening = tag
		found = true
		break
	}
	if !found {
		return "", false
	}
	start := opening.start
	tagEnd := opening.end
	if start < 0 || tagEnd > len(markup) || markup[start:tagEnd] != opening.raw {
		return "", false
	}
	depth := 1
	for offset := tagEnd; offset < len(markup); {
		rel := strings.IndexByte(markup[offset:], '<')
		if rel < 0 {
			return "", false
		}
		tokenStart := offset + rel
		if strings.HasPrefix(markup[tokenStart:], "<!--") {
			end := strings.Index(markup[tokenStart+4:], "-->")
			if end < 0 {
				return "", false
			}
			offset = tokenStart + 4 + end + 3
			continue
		}
		quote := byte(0)
		tokenEnd := -1
		for i := tokenStart + 1; i < len(markup); i++ {
			ch := markup[i]
			if quote != 0 {
				if ch == quote { quote = 0 }
				continue
			}
			if ch == '"' || ch == '\'' { quote = ch; continue }
			if ch == '>' { tokenEnd = i; break }
		}
		if tokenEnd < 0 {
			return "", false
		}
		raw := strings.TrimSpace(markup[tokenStart+1:tokenEnd])
		lower := strings.ToLower(raw)
		isClosingDiv := strings.HasPrefix(lower, "/div") && (len(lower) == 4 || strings.ContainsRune(" \\t\\r\\n\\f", rune(lower[4])))
		isOpeningDiv := strings.HasPrefix(lower, "div") && (len(lower) == 3 || strings.ContainsRune(" \\t\\r\\n\\f/", rune(lower[3])))
		if isClosingDiv {
			depth--
			if depth == 0 {
				return markup[tagEnd:tokenStart], true
			}
		} else if isOpeningDiv && !strings.HasSuffix(raw, "/") {
			depth++
		}
		offset = tokenEnd + 1
	}
	return "", false
}

func parityItemIDs(markup string) []int {
	var ids []int
	for _, tag := range parityTags(markup) {
		value := tag.attrs["id"]
		if !strings.HasPrefix(value, "item-") {
			continue
		}
		id, err := strconv.Atoi(strings.TrimPrefix(value, "item-"))
		if err == nil {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids
}

func parityWantIDs(items []parityItemFixture, done bool) []int {
	var ids []int
	for _, item := range items {
		if item.Completed == done {
			ids = append(ids, item.ID)
		}
	}
	sort.Ints(ids)
	return ids
}

func parityAssertIDs(t *testing.T, label, markup string, want []int) {
	t.Helper()
	got := parityItemIDs(markup)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s item IDs = %v, want exactly %v", label, got, want)
	}
}

func parityRenderOfflineSection(t *testing.T, section paritySectionFixture, showCompleted bool) string {
	t.Helper()
	items := make([]map[string]any, 0, len(section.Items))
	for _, item := range section.Items {
		items = append(items, map[string]any{
			"id": item.ID, "section_id": item.SectionID, "name": item.Name,
			"description": item.Description, "quantity": item.Quantity,
			"completed": item.Completed, "uncertain": item.Uncertain, "sort_order": item.SortOrder,
		})
	}
	input, err := json.Marshal(map[string]any{
		"section": map[string]any{"id": section.ID, "name": section.Name, "sort_order": 0, "sort_mode": section.SortMode},
		"items": items,
		"sections": []map[string]any{{"id": section.ID, "list_id": 4, "name": section.Name, "sort_order": 0, "sort_mode": section.SortMode}},
		"showCompleted": showCompleted, "mode": "manual",
	})
	if err != nil {
		t.Fatalf("marshal offline section fixture: %v", err)
	}
	const script = "const v=require('./static/offline-view.js'); const x=JSON.parse(process.argv[1]); console.log(v.section(x.section,x.items,x.sections,x.showCompleted,x.mode));"
	output, err := exec.Command("node", "-e", script, string(input)).Output()
	if err != nil {
		t.Fatalf("render offline section with Node: %v", err)
	}
	return string(output)
}

// Verify actual DOM-like containment and exact item membership for both
// renderers. This catches omitted, duplicated, and cross-grouped rows; merely
// comparing the positions of ID strings in the whole section cannot do so.
func TestOnlineOfflineSectionExactGroupingAndCounts(t *testing.T) {
	scenarios := []struct {
		name string
		showCompleted bool
		items []parityItemFixture
	}{
		{"mixed", true, []parityItemFixture{
			{ID: 27, SectionID: 12, Name: "Apples", Quantity: 2, SortOrder: 1},
			{ID: 28, SectionID: 12, Name: "Milk", Completed: true, SortOrder: 2},
			{ID: 29, SectionID: 12, Name: "Bread", SortOrder: 3},
			{ID: 30, SectionID: 12, Name: "Eggs", Completed: true, SortOrder: 4},
		}},
		{"all active", true, []parityItemFixture{
			{ID: 31, SectionID: 12, Name: "Rice"}, {ID: 32, SectionID: 12, Name: "Beans"},
		}},
		{"all completed visible", true, []parityItemFixture{
			{ID: 33, SectionID: 12, Name: "Tea", Completed: true},
		}},
		{"all completed hidden", false, []parityItemFixture{
			{ID: 34, SectionID: 12, Name: "Coffee", Completed: true},
		}},
		{"empty", true, []parityItemFixture{}},
		{"empty completed hidden", false, []parityItemFixture{}},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			section := paritySectionFixture{ID: 12, Name: "Produce", SortMode: "manual", Items: scenario.items}
			page := parityPageFixture{Section: section, Sections: []paritySectionFixture{section}, ShowCompleted: scenario.showCompleted}
			online := renderParityTemplate(t, "partials/section", page)
			offline := parityRenderOfflineSection(t, section, scenario.showCompleted)

			wantActive := parityWantIDs(scenario.items, false)
			wantCompleted := parityWantIDs(scenario.items, true)
			for _, rendered := range []struct{ label, markup string }{{"online", online}, {"offline", offline}} {
				active, ok := parityDivInner(rendered.markup, "active-items")
				if !ok {
					t.Fatalf("%s active-items container missing or malformed", rendered.label)
				}
				parityAssertIDs(t, rendered.label+" active container", active, wantActive)

				if scenario.showCompleted {
					wrapper, ok := parityDivInner(rendered.markup, "completed-wrapper")
					if !ok {
						t.Fatalf("%s completed wrapper missing", rendered.label)
					}
					completed, ok := parityDivInner(wrapper, "completed-items")
					if !ok {
						t.Fatalf("%s completed-items container missing inside wrapper", rendered.label)
					}
					parityAssertIDs(t, rendered.label+" completed container", completed, wantCompleted)
					if got := semanticTextAfterMarker(t, rendered.markup, "completed-count"); got != strconv.Itoa(len(wantCompleted)) {
						t.Errorf("%s completed count = %q, want %d", rendered.label, got, len(wantCompleted))
					}
				} else {
					if _, ok := parityDivInner(rendered.markup, "completed-wrapper"); rendered.label == "online" && ok {
						t.Error("online renderer should omit completed wrapper when completed items are disabled")
					}
					if rendered.label == "offline" {
						wrapperTag, wrapperFound := parityFindTag(rendered.markup, func(tag parityTag) bool {
							return tag.name == "div" && strings.Contains(" "+tag.attrs["class"]+" ", " completed-wrapper ")
						})
						wrapper, ok := parityDivInner(rendered.markup, "completed-wrapper")
						if !wrapperFound || !ok || !strings.Contains(" "+wrapperTag.attrs["class"]+" ", " hidden ") {
							t.Error("offline completed wrapper should remain present but hidden when completed items are disabled")
						}
						if ok {
							completed, found := parityDivInner(wrapper, "completed-items")
							if !found { t.Error("offline completed-items container missing") } else { parityAssertIDs(t, "offline hidden completed container", completed, wantCompleted) }
						}
					}
				}
			}

			totalCount := len(scenario.items)
			for label, markup := range map[string]string{"online": online, "offline": offline} {
				got := semanticTextAfterMarker(t, markup, "section-counter")
				want := fmt.Sprintf("%d/%d", len(wantCompleted), totalCount)
				if got != want {
					t.Errorf("%s section counter = %q, want %q", label, got, want)
				}
			}
		})
	}
}

