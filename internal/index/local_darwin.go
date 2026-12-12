package index

import (
	"io/fs"

	"golang.org/x/sys/unix"
)

func localEntry(path string, info fs.FileInfo) bool {
	if !info.IsDir() {
		return true
	}
	var st unix.Statfs_t
	return unix.Statfs(path, &st) == nil && st.Flags&unix.MNT_LOCAL != 0
}
