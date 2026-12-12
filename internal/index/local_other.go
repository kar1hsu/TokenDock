//go:build !darwin && !windows

package index

import "io/fs"

func localEntry(_ string, _ fs.FileInfo) bool { return true }
