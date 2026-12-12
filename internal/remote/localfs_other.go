//go:build !windows

package remote

import (
	"io/fs"
	"strings"
)

// 其他系统只用于开发和测试：根目录就是 /。
func listDrives() Listing {
	return Listing{Path: "", Folders: []Folder{{Name: "/", Path: "/"}}}
}

func isHidden(_ string, e fs.DirEntry) bool {
	return strings.HasPrefix(e.Name(), ".")
}
