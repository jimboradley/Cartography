package main

import (
	"bytes"
	"encoding/json"
	"html"
	"os/exec"
	"strings"
	"testing"
)

// parityTag is a deliberately narrow start-tag scanner for the controlled HTML
// fragments emitted by the parity templates. It is not a general HTML parser:
// it does not interpret raw-text elements or recover malformed HTML. Within the
// supported fragments it respects quoted '>' characters and keeps text content
// separate from attributes.
type parityTag struct {
	name string
	attrs map[string]string
	raw string
}

func parityTags(markup string) []parityTag {
	var tags []parityTag
	for offset := 0; offset < len(markup); {
		start := strings.IndexByte(markup[offset:], '<')
		if start < 0 { break }
		start += offset
		if start+1 >= len(markup) { break }
		if markup[start+1] == '/' || markup[start+1] == '!' || markup[start+1] == '?' {
			end := strings.IndexByte(markup[start+1:], '>')
			if end < 0 { break }
			offset = start + 1 + end + 1
			continue
		}
		quote := byte(0)
		end := -1
		for i := start+1; i < len(markup); i++ {
			c := markup[i]
			if quote != 0 {
				if c == quote { quote = 0 }
				continue
			}
			if c == '"' || c == '\'' { quote = c; continue }
			if c == '>' { end = i; break }
		}
		if end < 0 { break }
		raw := markup[start+1:end]
		tag := parityTag{attrs: map[string]string{}, raw: markup[start:end+1]}
		i := 0
		for i < len(raw) && raw[i] != ' ' && raw[i] != '\n' && raw[i] != '\t' && raw[i] != '/' { i++ }
		tag.name = strings.ToLower(raw[:i])
		for i < len(raw) {
			for i < len(raw) && (raw[i] == ' ' || raw[i] == '\n' || raw[i] == '\t' || raw[i] == '\r' || raw[i] == '/') { i++ }
			keyStart := i
			for i < len(raw) && raw[i] != '=' && raw[i] != ' ' && raw[i] != '\n' && raw[i] != '\t' && raw[i] != '\r' { i++ }
			if keyStart == i { i++; continue }
			key := strings.ToLower(raw[keyStart:i])
			for i < len(raw) && (raw[i] == ' ' || raw[i] == '\n' || raw[i] == '\t' || raw[i] == '\r') { i++ }
			value := ""
			if i < len(raw) && raw[i] == '=' {
				i++
				for i < len(raw) && (raw[i] == ' ' || raw[i] == '\n' || raw[i] == '\t' || raw[i] == '\r') { i++ }
				if i < len(raw) && (raw[i] == '"' || raw[i] == '\'') {
					q := raw[i]; i++; valueStart := i
					for i < len(raw) && raw[i] != q { i++ }
					value = raw[valueStart:i]
					if i < len(raw) { i++ }
				} else {
					valueStart := i
					for i < len(raw) && raw[i] != ' ' && raw[i] != '\n' && raw[i] != '\t' { i++ }
					value = raw[valueStart:i]
				}
			}
			tag.attrs[key] = html.UnescapeString(value)
		}
		tags = append(tags, tag)
		offset = end + 1
	}
	return tags
}

func parityFindTag(markup string, predicate func(parityTag) bool) (parityTag, bool) {
	for _, tag := range parityTags(markup) { if predicate(tag) { return tag, true } }
	return parityTag{}, false
}

func parityRequiredAttr(t *testing.T, tag parityTag, name string) string {
	t.Helper()
	value, ok := tag.attrs[name]
	if !ok { t.Fatalf("tag <%s> missing %s: %s", tag.name, name, tag.raw) }
	return value
}

func parityCompact(value string) string { return strings.Join(strings.Fields(value), "") }

func TestRenderedParityScannerAndActionContracts(t *testing.T) {
	section := paritySectionFixture{ID: 41, Name: "Pantry > Baking", SortMode: "manual", Items: []parityItemFixture{
		{ID: 101, SectionID: 41, Name: "Oatmeal \"Old Fashioned\"", Description: "Rolled oats & raisins", Quantity: 2, SortOrder: 1, Uncertain: true},
		{ID: 102, SectionID: 41, Name: "Tea <Earl Grey>", Description: "Loose-leaf", Quantity: 1, SortOrder: 2},
		{ID: 103, SectionID: 41, Name: "Coffee", Completed: true, Quantity: 0, SortOrder: 3},
	}}
	online := renderParityTemplate(t, "partials/section", parityPageFixture{Section: section, Sections: []paritySectionFixture{section, {ID: 42, Name: "Dairy", SortMode: "manual"}}, ShowCompleted: true})
	input, err := json.Marshal(map[string]any{
		"section": map[string]any{"id": 41, "name": section.Name, "sort_order": 0, "sort_mode": "manual"},
		"items": []map[string]any{
			{"id":101,"section_id":41,"name":section.Items[0].Name,"description":section.Items[0].Description,"quantity":2,"completed":false,"uncertain":true,"sort_order":1},
			{"id":102,"section_id":41,"name":section.Items[1].Name,"description":section.Items[1].Description,"quantity":1,"completed":false,"uncertain":false,"sort_order":2},
			{"id":103,"section_id":41,"name":"Coffee","description":"","quantity":0,"completed":true,"uncertain":false,"sort_order":3},
		},
		"sections": []map[string]any{{"id":41,"name":section.Name,"sort_order":0,"sort_mode":"manual"},{"id":42,"name":"Dairy","sort_order":1,"sort_mode":"manual"}},
		"showCompleted":true,"mode":"manual",
	})
	if err != nil { t.Fatal(err) }
	const script = "const v=require('./static/offline-view.js');const x=JSON.parse(process.argv[1]);process.stdout.write(v.section(x.section,x.items,x.sections,x.showCompleted,x.mode));"
	out, err := exec.Command("node", "-e", script, string(input)).Output()
	if err != nil { t.Fatalf("render offline section: %v", err) }
	offline := string(out)

	for label, markup := range map[string]string{"online":online,"offline":offline} {
		root, ok := parityFindTag(markup, func(tag parityTag) bool { return tag.attrs["id"] == "section-41" })
		if !ok { t.Fatalf("%s section root missing", label) }
		if got := parityRequiredAttr(t, root, "data-section-id"); got != "41" { t.Errorf("%s section id=%q",label,got) }
		if got := parityRequiredAttr(t, root, "data-sort-mode"); got != "manual" { t.Errorf("%s sort mode=%q",label,got) }
		for _, item := range section.Items {
			row, found := parityFindTag(markup, func(tag parityTag) bool { return tag.attrs["id"] == "item-" + itoaParity(item.ID) })
			if !found { t.Errorf("%s missing item %d",label,item.ID); continue }
			if got := row.attrs["data-completed"]; got != boolParity(item.Completed) { t.Errorf("%s item %d completed=%q",label,item.ID,got) }
			check, found := parityFindTag(markup, func(tag parityTag) bool { return tag.attrs["role"] == "checkbox" && tag.attrs["aria-label"] == item.Name })
			if !found { t.Errorf("%s item %d checkbox accessible name missing",label,item.ID); continue }
			if got := check.attrs["aria-checked"]; got != boolParity(item.Completed) { t.Errorf("%s item %d checked=%q",label,item.ID,got) }
		}
	}

	// Compare action contracts, not just function-name presence. These values
	// are the normalized handler expressions and the concrete data payload.
	for _, marker := range []string{"toggleUncertainFetch", "editItem", "moveItemDesktop", "deleteItemDirect", "open-mobile-action"} {
		findAction := func(markup string) parityTag {
			tag, ok := parityFindTag(markup, func(tag parityTag) bool { return strings.Contains(tag.attrs["@click"], marker) })
			if !ok { t.Fatalf("missing %s action", marker) }
			return tag
		}
		onlineAction, offlineAction := findAction(online), findAction(offline)
		if marker == "open-mobile-action" {
			for _, attr := range []string{"data-item-id","data-item-name","data-item-description","data-item-quantity","data-section-id","data-uncertain"} {
				if onlineAction.attrs[attr] != offlineAction.attrs[attr] { t.Errorf("mobile action %s differs: online=%q offline=%q",attr,onlineAction.attrs[attr],offlineAction.attrs[attr]) }
			}
			if onlineAction.attrs[":aria-label"] != "t('items.more_options')" || offlineAction.attrs[":aria-label"] != "t('items.more_options')" {
				t.Errorf("mobile action accessible-name binding is missing or changed")
			}
			continue
		}
		// The two renderers intentionally use slightly different Alpine
		// expressions (for example parseInt versus Number). Assert the complete
		// action contract and concrete targets on each side rather than comparing
		// syntax or accepting a loose match on a few incidental numbers.
		for label, action := range map[string]parityTag{"online": onlineAction, "offline": offlineAction} {
			handler := parityCompact(html.UnescapeString(action.attrs["@click"]))
			switch marker {
			case "toggleUncertainFetch":
				if !strings.Contains(handler, "toggleUncertainFetch(101)") {
					t.Errorf("%s uncertain-toggle target missing: %q", label, handler)
				}
			case "editItem":
				for _, required := range []string{"editItem(", "$el.dataset.itemId", "$el.dataset.itemName", "$el.dataset.itemDescription", "$el.dataset.itemQuantity"} {
					if !strings.Contains(handler, required) {
						t.Errorf("%s edit action missing %q: %q", label, required, handler)
					}
				}
			case "moveItemDesktop":
				if !strings.Contains(handler, "moveItemDesktop(101,41,42)") {
					t.Errorf("%s move action target missing: %q", label, handler)
				}
			case "deleteItemDirect":
				if !strings.Contains(handler, "deleteItemDirect(101,41)") || !strings.Contains(handler, "confirm(") {
					t.Errorf("%s delete action contract missing confirmation or target: %q", label, handler)
				}
			}
		}
	}

	for _, action := range []struct{ value, label string }{
		{"edit","t('common.edit')"},
		{"quick-add","t('items.quick_add')"},
	} {
		for name, markup := range map[string]string{"online":online,"offline":offline} {
			tag, ok := parityFindTag(markup, func(tag parityTag) bool { return tag.attrs["data-section-action"] == action.value })
			if !ok { t.Errorf("%s section action %s missing",name,action.value); continue }
			if tag.attrs[":aria-label"] != action.label { t.Errorf("%s %s accessible-name binding=%q",name,action.value,tag.attrs[":aria-label"]) }
		}
	}
}

func itoaParity(value int) string {
	if value == 0 { return "0" }
	var buffer [20]byte
	i := len(buffer)
	for value > 0 { i--; buffer[i] = byte('0' + value%10); value /= 10 }
	return string(buffer[i:])
}
func boolParity(value bool) string { if value { return "true" }; return "false" }

// Keep the scanner honest: a greater-than sign inside a quoted value is not
// the end of a tag, and text that resembles an attribute is not an attribute.
func TestParityTagScannerRespectsQuotedValues(t *testing.T) {
	tags := parityTags(`<div data-name="A > B" title='x > y'>literal data-id="wrong"</div>`)
	if len(tags) != 1 { t.Fatalf("got %d start tags, want 1",len(tags)) }
	if tags[0].attrs["data-name"] != "A > B" || tags[0].attrs["title"] != "x > y" {
		t.Fatalf("quoted attributes parsed incorrectly: %#v",tags[0].attrs)
	}
	if _, ok := tags[0].attrs["data-id"]; ok { t.Fatal("text content was incorrectly parsed as an attribute") }
}
