package cmd

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/luisnquin/nao/v3/internal/config"
	"github.com/rs/zerolog"
)

func TestRichPresenceIsOptIn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("discord uses a named pipe on windows")
	}

	dir, err := os.MkdirTemp("/tmp", "nao-ipc")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)

	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "discord-ipc-0"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	logger := zerolog.Nop()
	handleRichPresence(&config.App{}, &logger, "Editing")

	listener.SetDeadline(time.Now().Add(200 * time.Millisecond))

	conn, err := listener.Accept()
	if err == nil {
		conn.Close()
		t.Fatal("connected to discord without discordRichPresence enabled")
	}

	var netErr net.Error
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Fatal(err)
	}
}
