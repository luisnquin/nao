package internal

import (
	"os"
	"slices"
)

// Program metadata.
const (
	AppName = "nao"
	Kind    = "azoricum"
	Version = "v3.3.0"
)

// Supported terminal editors.
const (
	NVim    = "nvim"
	Nano    = "nano"
	Vim     = "vim"
	Builtin = "builtin"
)

// Read write permissions for current user.
const PermReadWrite = 0o600

// Global flags.
var (
	NoColor bool
	Debug   bool = slices.Contains(os.Args, "--debug")
)
