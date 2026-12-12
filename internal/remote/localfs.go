package remote

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// 本文件处理 Windows 本机的文件夹，和 Mac 端的接口保持一致，方便页面用同一套界面浏览两边。

// ListLocalFolders 列出本机某个文件夹里的子文件夹。dir 为空时列出所有磁盘。
func ListLocalFolders(dir string) (Listing, error) {
	if dir == "" {
		return listDrives(), nil
	}
	dir = filepath.Clean(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Listing{}, fmt.Errorf("无法打开文件夹 %s：%w", dir, err)
	}
	l := Listing{Path: dir, Folders: []Folder{}}
	if parent := filepath.Dir(dir); parent != dir {
		l.Parent = parent
	} else {
		l.Parent = "" // 已经是磁盘根目录，上一级是磁盘列表
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		full := filepath.Join(dir, e.Name())
		l.Folders = append(l.Folders, Folder{Name: e.Name(), Path: full, Hidden: isHidden(full, e)})
	}
	sortFolders(l.Folders)
	return l, nil
}

// MakeLocalFolder 在本机的 parent 文件夹里新建名为 name 的文件夹，返回新文件夹的完整路径。
func MakeLocalFolder(parent, name string) (string, error) {
	if err := CheckFolderName(name); err != nil {
		return "", err
	}
	full := filepath.Join(parent, name)
	if err := os.Mkdir(full, 0o755); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("已经有同名的文件夹或文件：%s", full)
		}
		return "", fmt.Errorf("无法新建文件夹：%w", err)
	}
	return full, nil
}

// LocalFolderState 检查本机的文件夹是否存在、是否为空。
func LocalFolderState(dir string) (exists, empty bool, err error) {
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if !info.IsDir() {
		return false, false, fmt.Errorf("%s 不是文件夹", dir)
	}
	f, err := os.Open(dir)
	if err != nil {
		return true, false, err
	}
	defer f.Close()
	_, err = f.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		return true, true, nil
	}
	return true, false, err
}

func sortFolders(folders []Folder) {
	sort.Slice(folders, func(i, j int) bool {
		return strings.ToLower(folders[i].Name) < strings.ToLower(folders[j].Name)
	})
}
