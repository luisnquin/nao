package cmd

import (
	"bytes"
	"fmt"
	"regexp"
	"testing"

	"github.com/luisnquin/nao/v3/internal/models"
)

func TestGrepNotes(t *testing.T) {
	notes := []models.Note{
		{Tag: "b", Content: "Milk\nbread"},
		{Tag: "a", Content: "no\nmilk shake"},
	}

	var out bytes.Buffer
	n := grepNotes(&out, notes, regexp.MustCompile("(?i)milk"), fmt.Sprint, fmt.Sprint)

	if want := "a:2:milk shake\nb:1:Milk\n"; out.String() != want || n != 2 {
		t.Errorf("got %d matches %q, want %q", n, out.String(), want)
	}
}
