package note

import (
	"errors"
	"testing"

	"github.com/luisnquin/nao/v3/internal/data"
	"github.com/luisnquin/nao/v3/internal/models"
)

func TestValidateNewTag(t *testing.T) {
	repo := NewRepository(&data.Buffer{Notes: map[string]models.Note{"k": {Tag: "taken"}}})

	cases := map[string]error{
		"my-note_1@x": nil,
		"":            ErrTagNotProvided,
		"a[b":         ErrTagInvalid,
		"a^b":         ErrTagInvalid,
		"taken":       ErrTagAlreadyExists,
	}

	for tag, want := range cases {
		if err := repo.ValidateNewTag(tag); !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", tag, err, want)
		}
	}
}
