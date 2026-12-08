package note

import "errors"

var ErrNoteNotFound = errors.New("note not found")

// ShortKeySize is the length of the abbreviated key shown to users.
const ShortKeySize = 10
