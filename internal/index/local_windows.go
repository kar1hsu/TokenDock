package index

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

func singleLink(f *os.File, _ fs.FileInfo) bool {
	var info windows.ByHandleFileInformation
	return windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info) == nil && info.NumberOfLinks == 1
}

func localEntry(path string, info fs.FileInfo) bool {
	if attr, ok := info.Sys().(*syscall.Win32FileAttributeData); ok && attr.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return false
	}
	drive, err := windows.UTF16PtrFromString(filepath.VolumeName(path) + "\\")
	return err == nil && windows.GetDriveType(drive) != windows.DRIVE_REMOTE
}
