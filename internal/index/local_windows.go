package index

import (
	"io/fs"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

func localEntry(path string, info fs.FileInfo) bool {
	if attr, ok := info.Sys().(*syscall.Win32FileAttributeData); ok && attr.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return false
	}
	drive, err := windows.UTF16PtrFromString(filepath.VolumeName(path) + "\\")
	return err == nil && windows.GetDriveType(drive) != windows.DRIVE_REMOTE
}
