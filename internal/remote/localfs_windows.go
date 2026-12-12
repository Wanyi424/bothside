package remote

import (
	"io/fs"
	"os"
	"syscall"
)

// listDrives 列出本机所有可以访问的磁盘。
func listDrives() Listing {
	l := Listing{Path: "", Folders: []Folder{}}
	for c := 'A'; c <= 'Z'; c++ {
		root := string(c) + `:\`
		if _, err := os.Stat(root); err == nil {
			l.Folders = append(l.Folders, Folder{Name: string(c) + ":", Path: root})
		}
	}
	return l
}

// isHidden 判断文件夹是否带有"隐藏"或"系统"属性。
func isHidden(_ string, e fs.DirEntry) bool {
	info, err := e.Info()
	if err != nil {
		return false
	}
	if attrs, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		return attrs.FileAttributes&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM) != 0
	}
	return false
}
