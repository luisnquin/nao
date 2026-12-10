package utils_test

import (
	"testing"

	"github.com/luisnquin/nao/v3/internal/utils"
)

func TestCalculateNearestString(t *testing.T) {
	tags := []string{"todo", "shopping-list"}

	tests := map[string]string{
		"todp":         "todo",
		"nope":         "",
		"shoping-list": "shopping-list",
		"x":            "",
	}

	for target, want := range tests {
		if got := utils.CalculateNearestString(tags, target); got != want {
			t.Errorf("%q: got %q, want %q", target, got, want)
		}
	}
}
