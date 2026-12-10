package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/luisnquin/nao/v3/internal/models"
)

func TestSortNotes(t *testing.T) {
	notes := []models.Note{{Tag: "b", Content: "x"}, {Tag: "c", Content: "xxx"}, {Tag: "a", Content: "xx"}}

	for by, want := range map[string]string{"tag": "abc", "size": "cab"} {
		if err := sortNotes(notes, by); err != nil {
			t.Fatal(err)
		}

		got := notes[0].Tag + notes[1].Tag + notes[2].Tag
		if got != want {
			t.Errorf("%s: got %s, want %s", by, got, want)
		}
	}

	if sortNotes(notes, "nope") == nil {
		t.Error("expected an error for an unknown field")
	}
}

func TestPrintRecords(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	notes := []models.Note{{
		Key: "abc", Tag: "t", Content: "one two\nthree", LastUpdate: at,
		TimeSpent: 90 * time.Second, Version: 2,
	}}

	var out bytes.Buffer
	if err := printRecords(&out, notes, false); err != nil {
		t.Fatal(err)
	}

	var got []map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	want := map[string]any{
		"id": "abc", "tag": "t", "size": 13.0, "lines": 2.0, "words": 3.0,
		"lastUpdate": "2026-01-02T03:04:05Z", "timeSpent": 90.0, "version": 2.0,
	}
	for k, v := range want {
		if got[0][k] != v {
			t.Errorf("%s: got %v, want %v", k, got[0][k], v)
		}
	}

	if _, ok := got[0]["createdAt"]; ok {
		t.Error("zero createdAt should be omitted")
	}

	out.Reset()
	if err := printRecords(&out, notes, true); err != nil {
		t.Fatal(err)
	}

	if want := "abc,t,13,2,3,2026-01-02T03:04:05Z,,90,2"; !strings.Contains(out.String(), want) {
		t.Errorf("csv row missing %q in %q", want, out.String())
	}
}
