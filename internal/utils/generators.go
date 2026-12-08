package utils

import (
	"strings"

	"github.com/google/uuid"
)

// Generates a new key by removing the '-' from a new uuid.
func GenerateKey() string {
	return strings.ReplaceAll(uuid.NewString(), "-", "")
}
