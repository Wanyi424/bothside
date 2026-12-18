package remote

import (
	"bothside/internal/config"
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
)

// Listing 是一个文件夹里的子文件夹列表。
type Listing struct {
	Path    string   `json:"path"`
	Parent  string   `json:"parent,omitempty"`
	Folders []Folder `json:"folders"`
}

// Folder 是一个子文件夹。
type Folder struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Hidden bool   `json:"hidden"`
}

// 远程脚本的退出码。
const (
	exitCannotOpen = 3
	exitMkdirFail  = 4
)

// path 为空时进入用户主目录。先输出所在文件夹的完整路径，再逐个输出子文件夹（以 NUL 分隔）。
const listScript = `if [ -z "$1" ]; then cd || exit 3; else cd -- "$1" 2>/dev/null || exit 3; fi
pwd
find . -mindepth 1 -maxdepth 1 -type d -print0 || exit 3`

// List 列出 远端某个文件夹里的子文件夹。dir 为空时列出用户主目录。
func (s Files) List(ctx context.Context, d config.Device, dir string) (Listing, error) {
	if d.Method == "local" {
		return ListLocalFolders(dir)
	}
	if dir == "" && d.Home != "" {
		dir = d.Home
	}
	out, err := s.Run(ctx, d, listScript, dir)
	if err != nil {
		return Listing{}, folderError(d, err, dir)
	}
	listing, err := parseListing(out)
	if err != nil {
		return Listing{}, err
	}
	return listing, nil
}

func parseListing(out []byte) (Listing, error) {
	head, rest, ok := bytes.Cut(out, []byte("\n"))
	if !ok {
		return Listing{}, fmt.Errorf("设备返回的内容格式不对：%q", string(out))
	}
	dir := string(head)
	l := Listing{Path: dir, Folders: []Folder{}}
	if dir != "/" {
		l.Parent = path.Dir(dir)
	}
	for _, item := range bytes.Split(rest, []byte{0}) {
		name := strings.TrimPrefix(string(item), "./")
		if name == "" {
			continue
		}
		l.Folders = append(l.Folders, Folder{Name: name, Path: path.Join(dir, name), Hidden: strings.HasPrefix(name, ".")})
	}
	sortFolders(l.Folders)
	return l, nil
}

const mkdirScript = `cd -- "$1" 2>/dev/null || exit 3
mkdir -- "$2" || exit 4`

// Mkdir 在 远端的 parent 文件夹里新建名为 name 的文件夹，返回新文件夹的完整路径。
func (s Files) Mkdir(ctx context.Context, d config.Device, parent, name string) (string, error) {
	if d.Method == "local" {
		return MakeLocalFolder(parent, name)
	}
	if err := CheckFolderName(name); err != nil {
		return "", err
	}
	if _, err := s.Run(ctx, d, mkdirScript, parent, name); err != nil {
		return "", folderError(d, err, parent)
	}
	return path.Join(parent, name), nil
}

// 输出 missing、empty 或 nonempty。
const dirStateScript = `cd -- "$1" 2>/dev/null || { echo missing; exit 0; }
entries=$(ls -A) || exit 3
if [ -z "$entries" ]; then echo empty; else echo nonempty; fi`

// FolderState 检查 远端的文件夹是否存在、是否为空。
func (s Files) FolderState(ctx context.Context, d config.Device, dir string) (exists, empty bool, err error) {
	if d.Method == "local" {
		return LocalFolderState(dir)
	}
	out, err := s.Run(ctx, d, dirStateScript, dir)
	if err != nil {
		return false, false, folderError(d, err, dir)
	}
	switch strings.TrimSpace(string(out)) {
	case "missing":
		return false, false, nil
	case "empty":
		return true, true, nil
	case "nonempty":
		return true, false, nil
	default:
		return false, false, fmt.Errorf("设备返回的内容格式不对：%q", string(out))
	}
}

func folderError(d config.Device, err error, dir string) error {
	var re *RunError
	if !errors.As(err, &re) {
		return err
	}
	switch re.ExitCode {
	case exitCannotOpen:
		return fmt.Errorf("无法打开 %s 上的文件夹 %s，请检查路径和访问权限", d.Name, dir)
	case exitMkdirFail:
		return fmt.Errorf("无法在 %s 上新建文件夹：%s", d.Name, strings.TrimSpace(re.Stderr))
	default:
		return fmt.Errorf("无法访问 %s：%w", d.Name, err)
	}
}

// CheckFolderName 检查新文件夹的名称。这里同时排除 Windows 不允许的字符，因为同一个名称常常要在两边都用。
func CheckFolderName(name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("请填写文件夹名称")
	}
	if name == "." || name == ".." {
		return errors.New("文件夹名称不能是 . 或 ..")
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return errors.New(`文件夹名称不能包含这些字符：/ \ : * ? " < > |`)
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return errors.New("文件夹名称不能以句点或空格结尾")
	}
	return nil
}
