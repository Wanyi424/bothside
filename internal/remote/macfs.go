package remote

import (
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
find . -mindepth 1 -maxdepth 1 -type d -print0
exit 0`

// ListMacFolders 列出 Mac 上某个文件夹里的子文件夹。dir 为空时列出用户主目录。
func (s *SSH) ListMacFolders(ctx context.Context, host, dir string) (Listing, error) {
	out, err := s.Run(ctx, host, listScript, dir)
	if err != nil {
		return Listing{}, macFSError(err, dir)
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
		return Listing{}, fmt.Errorf("Mac 返回的内容格式不对：%q", string(out))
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

// MakeMacFolder 在 Mac 上的 parent 文件夹里新建名为 name 的文件夹，返回新文件夹的完整路径。
func (s *SSH) MakeMacFolder(ctx context.Context, host, parent, name string) (string, error) {
	if err := CheckFolderName(name); err != nil {
		return "", err
	}
	if _, err := s.Run(ctx, host, mkdirScript, parent, name); err != nil {
		return "", macFSError(err, parent)
	}
	return path.Join(parent, name), nil
}

// 输出 missing、empty 或 nonempty。
const dirStateScript = `cd -- "$1" 2>/dev/null || { echo missing; exit 0; }
if [ -z "$(ls -A)" ]; then echo empty; else echo nonempty; fi`

// MacFolderState 检查 Mac 上的文件夹是否存在、是否为空。
func (s *SSH) MacFolderState(ctx context.Context, host, dir string) (exists, empty bool, err error) {
	out, err := s.Run(ctx, host, dirStateScript, dir)
	if err != nil {
		return false, false, macFSError(err, dir)
	}
	switch strings.TrimSpace(string(out)) {
	case "missing":
		return false, false, nil
	case "empty":
		return true, true, nil
	case "nonempty":
		return true, false, nil
	default:
		return false, false, fmt.Errorf("Mac 返回的内容格式不对：%q", string(out))
	}
}

func macFSError(err error, dir string) error {
	var re *RunError
	if !errors.As(err, &re) {
		return err
	}
	switch re.ExitCode {
	case exitCannotOpen:
		return fmt.Errorf("无法打开 Mac 上的文件夹 %s：它不存在，或者没有访问权限。如果是\"文稿\"\"桌面\"\"下载\"等文件夹，"+
			"需要在 Mac 的\"远程登录\"设置里开启\"允许远程用户完全磁盘访问\"", dir)
	case exitMkdirFail:
		return fmt.Errorf("无法在 Mac 上新建文件夹：%s", strings.TrimSpace(re.Stderr))
	default:
		return fmt.Errorf("无法访问 Mac：%w", err)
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
