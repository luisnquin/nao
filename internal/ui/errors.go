package ui

import (
	"fmt"
	"os"

	"github.com/gookit/color"
)

func Error(message string) {
	fmt.Fprint(os.Stderr, color.HEX("#e63758").Sprintf("Error: %s\n", message))
}

func Errorf(message string, more ...any) {
	Error(fmt.Sprintf(message, more...))
}

func Fatal(message string) {
	fmt.Fprint(os.Stderr, color.HEX("#c41f3e").Sprintf("boom 💥, %s\n", message))
}

func Fatalf(message string, more ...any) {
	Fatal(fmt.Sprintf(message, more...))
}

func Warn(message string) {
	fmt.Fprint(os.Stderr, color.HEX("#fafa91").Sprintf("Warn: %s\n", message))
}

func Warnf(message string, more ...any) {
	Warn(fmt.Sprintf(message, more...))
}
