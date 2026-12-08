package main

import (
	"os"
	"path"

	"github.com/luisnquin/nao/v3/internal"
)

func getAppLogsWriter() *os.File {
	fp := path.Join(os.TempDir(), "nao.log")
	flags := os.O_CREATE | os.O_RDWR | os.O_APPEND

	lf, err := os.OpenFile(fp, flags, internal.PermReadWrite)
	if err != nil {
		panic(err)
	}

	return lf
}
