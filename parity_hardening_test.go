package main

import (
	"html"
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
	start int
	end int
}

func parityTags(markup string) []parityTag {
	var tags []parityTag
	for offset := 0; offset < len(markup); {
		start := strings.IndexByte(markup[offset:], '<')
		if start < 0 { break }
		start += offset
		if start+1 >= len(markup) { break }
		// HTML comments can contain tag-like text. Skip the complete comment,
		// rather than stopping at the first '>' and accidentally parsing its body.
		if strings.HasPrefix(markup[start:], "<!--") {
			end := strings.Index(markup[start+4:], "-->")
			if end < 0 { break }
			offset = start + 4 + end + 3
			continue
		}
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
		tag := parityTag{attrs: map[string]string{}, raw: markup[start:end+1], start: start, end: end + 1}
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
		offset = end + 1

		// Raw-text elements are opaque to this deliberately narrow scanner.
		// Skip the opening element as well as its contents so callers only see
		// ordinary markup outside script/style blocks.
		if tag.name == "script" || tag.name == "style" {
			lower := strings.ToLower(markup[offset:])
			closing := "</" + tag.name
			closeAt := strings.Index(lower, closing)
			if closeAt < 0 { break }
			closeEnd := strings.IndexByte(markup[offset+closeAt:], '>')
			if closeEnd < 0 { break }
			offset += closeAt + closeEnd + 1
			continue
		}
		tags = append(tags, tag)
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

// Keep the scanner honest for generated fragments: comments and raw-text
// elements are skipped, quoted '>' characters do not terminate a tag, and text
// resembling an attribute is not parsed as one. This is not a general HTML
// parser and does not attempt browser-style recovery from malformed markup.
func TestParityTagScannerSkipsCommentsAndRawText(t *testing.T) {
	markup := `<!-- <img data-id="comment"> -->
<script>const example = "<div data-id='script'>";</script>
<style>.example::before { content: "<span data-id='style'>"; }</style>
<div data-id="real">visible</div>`
	tags := parityTags(markup)
	if len(tags) != 1 {
		t.Fatalf("got %d parsed start tags, want only the real div: %#v", len(tags), tags)
	}
	if got := tags[0].attrs["data-id"]; got != "real" {
		t.Fatalf("parsed data-id = %q, want real", got)
	}
}

func TestParityTagScannerRespectsQuotedValues(t *testing.T) {
	tags := parityTags(`<div data-name="A > B" title='x > y'>literal data-id="wrong"</div>`)
	if len(tags) != 1 { t.Fatalf("got %d start tags, want 1",len(tags)) }
	if tags[0].attrs["data-name"] != "A > B" || tags[0].attrs["title"] != "x > y" {
		t.Fatalf("quoted attributes parsed incorrectly: %#v",tags[0].attrs)
	}
	if _, ok := tags[0].attrs["data-id"]; ok { t.Fatal("text content was incorrectly parsed as an attribute") }
}
