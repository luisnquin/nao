package note

import (
	"errors"
	"regexp"
)

var rxTag = regexp.MustCompile(`^[A-Za-z0-9_@-]+$`)

var (
	ErrTagAlreadyExists = errors.New("tag already exists")
	ErrTagNotProvided   = errors.New("tag not provided")
	ErrTagInvalid       = errors.New("tag invalid")
)

func (r NotesRepository) ValidateNewTag(tag string) error {
	if tag == "" {
		return ErrTagNotProvided
	}

	if !rxTag.MatchString(tag) {
		return ErrTagInvalid
	}

	if r.TagExists(tag) {
		return ErrTagAlreadyExists
	}

	return nil
}
