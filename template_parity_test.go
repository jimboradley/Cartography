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

func TestOnlineItemTemplateEscapesUserContent(t *testing.T) {
	tmpl, err := template.ParseFiles("templates/partials/item.html")
	if err != nil {
		t.Fatalf("parse item template: %v", err)
	}

	payload := `'"><img src=x onerror="alert(1)">&`
	data := struct {
		Item     parityItemFixture
		Sections []parityItemFixture
	}{
		Item: parityItemFixture{
			ID: 27, SectionID: 12, Name: payload, Description: payload,
			Quantity: 2, SortOrder: 3,
		},
		Sections: []parityItemFixture{},
	}

	var output bytes.Buffer
	if err := tmpl.ExecuteTemplate(&output, "partials/item", data); err != nil {
		t.Fatalf("render item template: %v", err)
	}
	rendered := output.String()
	if strings.Contains(rendered, "<img") {
		t.Fatal("user-provided markup was rendered as an HTML element")
	}
	if !strings.Contains(rendered, "&lt;img") {
		t.Fatal("user-provided markup was not HTML-escaped")
	}
	if !strings.Contains(rendered, "aria-label=") || !strings.Contains(rendered, "aria-checked=") {
		t.Fatal("rendered item lost its checkbox accessibility attributes")
	}
	if !strings.Contains(rendered, "data-item-name=") {
		t.Fatal("rendered item lost its action-menu data attributes")
	}
}
