//go:build !windows

package index

import (
	"io/fs"
	"os"
	"syscall"
)

func singleLink(_ *os.File, info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}
