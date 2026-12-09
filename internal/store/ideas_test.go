package store

import (
	"slices"
	"strings"
	"testing"
)

func TestIdeaURLs(t *testing.T) {
	first := "https://github.com/mostlygeek/llama-swap"
	second := "https://www.scholar-inbox.com/conference/neurips/2026"
	body := first + "\n\ndas\n\n" + first + "\n\nist\n\n" + second + "\n\nein Test\n\n" +
		"[Handbuch](https://en.wikipedia.org/wiki/Name_(computer_science)).\n" +
		"(<https://example.org/detail?q=1&mode=two>), https://example.net/page.\n" +
		"https://person:secret@example.net/privat"
	want := []string{first, second, "https://en.wikipedia.org/wiki/Name_(computer_science)", "https://example.org/detail?q=1&mode=two", "https://example.net/page"}
	if got := ideaURLs(body); !slices.Equal(got, want) {
		t.Fatalf("ideaURLs returned %q, want %q", got, want)
	}
}

func TestIdeaTaskText(t *testing.T) {
	for _, test := range []struct{ body, title, notes string }{
		{"  Radlicht kaufen  ", "Radlicht kaufen", ""},
		{"Die erste Zeile als kurze Aufgabe und\nmehr Kontext", "Die erste Zeile als kurze Aufgabe", "und\nmehr Kontext"},
		{"Neue Idee\r\nErklärung mit Kontext", "Neue Idee", "Erklärung mit Kontext"},
		{strings.Repeat("ä", 121), strings.Repeat("ä", 120), "ä"},
	} {
		title, notes := ideaTaskText(test.body)
		if title != test.title || notes != test.notes {
			t.Errorf("ideaTaskText(%q) = (%q, %q), want (%q, %q)", test.body, title, notes, test.title, test.notes)
		}
	}
}

func TestCapturedTaskRetainsSharedLink(t *testing.T) {
	const source = "https://example.org/article?q=1"
	for _, test := range []struct{ body, title, notes string }{
		{source, "example.org", "<" + source + ">"},
		{"Artikel lesen\n\nBeim zweiten Abschnitt anfangen.\n\n" + source, "Artikel lesen", "Beim zweiten Abschnitt anfangen.\n\n<" + source + ">"},
	} {
		task := capturedTask(test.body, "")
		if task.Title != test.title || task.Notes != test.notes {
			t.Errorf("capturedTask(%q) = (%q, %q), want (%q, %q)", test.body, task.Title, task.Notes, test.title, test.notes)
		}
	}
}
