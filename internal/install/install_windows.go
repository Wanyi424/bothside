// Package install 负责安装和卸载 bothside（见 docs/design.md 第 20 节）。
//
// 安装位置是 %LOCALAPPDATA%\Programs\bothside，只为当前用户安装，不需要管理员权限。
// 卸载时保留配置文件和 SSH 密钥。
package install

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"bothside/internal/icon"
	"bothside/internal/mutagen"
	"bothside/internal/winsys"
)

const (
	// InstanceName 是 bothside 防止重复运行用的互斥量名称，用来判断 bothside 是否正在运行。
	InstanceName = `Local\bothside-single-instance`
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\bothside`
	title        = "bothside 安装程序"
)

// Dir 返回安装位置。
func Dir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "bothside")
}

func shortcutPath() string {
	return filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`, "bothside.lnk")
}

// Running 判断 bothside 是否正在运行。
func Running() bool {
	name, _ := windows.UTF16PtrFromString(InstanceName)
	h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, name)
	if err != nil {
		return false
	}
	windows.CloseHandle(h)
	return true
}

// Install 把 payload 里的文件装到安装位置，创建开始菜单快捷方式和卸载信息，然后启动 bothside。
func Install(payload fs.FS, version string) error {
	dir := Dir()
	if !winsys.Confirm(title, fmt.Sprintf("将安装 bothside %s 到：\n%s\n\n安装后会自动打开控制面板，第一次使用会进入新手向导。\n\n是否继续？", version, dir)) {
		return nil
	}
	if Running() {
		return fail("bothside 正在运行。请先从任务栏右下角的托盘图标菜单里退出 bothside，再重新运行安装程序。")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fail("无法创建安装文件夹：%v", err)
	}
	if err := installPayload(payload, dir); err != nil {
		return fail("%v\n\n如果 Mutagen 同步服务正在从这个位置运行，请先退出 bothside 再安装。", err)
	}
	icoPath := filepath.Join(dir, "bothside.ico")
	if err := os.WriteFile(icoPath, icon.ICO(icon.Normal), 0o644); err != nil {
		return fail("无法写入图标：%v", err)
	}
	exe := filepath.Join(dir, "bothside.exe")
	if err := createShortcut(exe, icoPath); err != nil {
		return fail("无法创建开始菜单快捷方式：%v", err)
	}
	if err := registerUninstall(dir, exe, icoPath, version); err != nil {
		return fail("无法写入卸载信息：%v", err)
	}
	if err := exec.Command(exe).Start(); err != nil {
		return fail("安装完成，但启动 bothside 失败：%v\n\n可以从开始菜单打开 bothside。", err)
	}
	return nil
}

func fail(format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	_ = winsys.Alert(title, msg)
	return errors.New(msg)
}

// 安装器只嵌入指定文件。同版本的 mutagen.exe 可能正被同步服务占用，
// 但它的版本不能说明辅助程序包已经安装，首次安装和修复都要写入辅助程序包。
func installPayload(payload fs.FS, dir string) error {
	files, err := fs.ReadDir(payload, ".")
	if err != nil {
		return fmt.Errorf("无法读取安装包：%w", err)
	}
	for _, file := range files {
		name := file.Name()
		target := filepath.Join(dir, name)
		if name == "mutagen.exe" && sameMutagen(target) {
			continue
		}
		if err := copyFromFS(payload, name, target); err != nil {
			return fmt.Errorf("无法写入 %s：%w", target, err)
		}
	}
	return nil
}

// sameMutagen 判断已安装的 Mutagen 是否就是内置的版本。
func sameMutagen(exe string) bool {
	if _, err := os.Stat(exe); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := winsys.RunCommand(ctx, exe, "version")
	return err == nil && strings.TrimSpace(out) == mutagen.Version
}

func copyFromFS(payload fs.FS, name, target string) error {
	data, err := fs.ReadFile(payload, name)
	if err != nil {
		return err
	}
	tmp := target + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func createShortcut(exe, ico string) error {
	_, err := winsys.RunPowerShell(context.Background(), fmt.Sprintf(`
$s = (New-Object -ComObject WScript.Shell).CreateShortcut(%s)
$s.TargetPath = %s
$s.WorkingDirectory = %s
$s.IconLocation = %s
$s.Description = 'bothside：在 Windows 和 Mac 之间同步文件夹'
$s.Save()`, winsys.PSQuote(shortcutPath()), winsys.PSQuote(exe), winsys.PSQuote(filepath.Dir(exe)), winsys.PSQuote(ico)))
	return err
}

func registerUninstall(dir, exe, ico, version string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	values := map[string]string{
		"DisplayName":     "bothside",
		"DisplayVersion":  version,
		"Publisher":       "bothside",
		"InstallLocation": dir,
		"DisplayIcon":     ico,
		"UninstallString": fmt.Sprintf(`"%s" --uninstall`, exe),
	}
	for name, v := range values {
		if err := k.SetStringValue(name, v); err != nil {
			return err
		}
	}
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
	return nil
}

// Uninstall 卸载 bothside：停止同步服务（询问后）、删除开机自启、快捷方式、卸载信息和安装文件夹。
// 配置文件和 SSH 密钥保留。由 bothside.exe --uninstall 调用。
func Uninstall() error {
	const t = "卸载 bothside"
	if !winsys.Confirm(t, "确定要卸载 bothside 吗？\n\n配置文件和 SSH 密钥会保留，以后重新安装可以继续使用。") {
		return nil
	}
	if Running() {
		_ = winsys.Alert(t, "bothside 正在运行。请先从任务栏右下角的托盘图标菜单里退出 bothside，再卸载。")
		return errors.New("bothside 正在运行")
	}
	dir := Dir()
	mut := filepath.Join(dir, "mutagen.exe")
	if daemonRunning(mut) && winsys.Confirm(t, "Mutagen 同步服务还在运行。是否停止它？\n\n"+
		"选\"是\"：停止同步服务，所有同步会话暂停同步（会话和文件都不受影响）。\n"+
		"选\"否\"：同步服务继续运行，但安装文件夹里的 Mutagen 文件可能无法删除。") {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_, _ = winsys.RunCommand(ctx, mut, "daemon", "stop")
		cancel()
	}

	var problems []string
	if err := winsys.SetAutostart(false); err != nil {
		problems = append(problems, "取消开机自启："+err.Error())
	}
	if err := os.Remove(shortcutPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		problems = append(problems, "删除开始菜单快捷方式："+err.Error())
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, uninstallKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
		problems = append(problems, "删除卸载信息："+err.Error())
	}

	msg := "bothside 已卸载。\n\n以下内容保留：\n· 配置文件：%APPDATA%\\bothside\n· SSH 密钥和 SSH 配置（Windows 和 Mac 两边）\n" +
		"· Windows 防火墙规则\"bothside 控制面板\"（删除需要管理员权限，可以在\"高级安全 Windows Defender 防火墙\"里手动删除）"
	if len(problems) > 0 {
		msg += "\n\n以下步骤没有完成：\n" + strings.Join(problems, "\n")
	}
	_ = winsys.Alert(t, msg)

	// 正在运行的卸载程序就在安装文件夹里，不能删除自己：退出后由 cmd 稍等片刻再删除整个文件夹。
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/c",
		fmt.Sprintf(`ping 127.0.0.1 -n 3 > nul & rmdir /s /q "%s"`, dir))
	cmd.SysProcAttr = hiddenDetached()
	return cmd.Start()
}

func daemonRunning(mut string) bool {
	if _, err := os.Stat(mut); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, mut, "sync", "list")
	cmd.Env = append(os.Environ(), "MUTAGEN_DISABLE_AUTOSTART=1")
	cmd.SysProcAttr = hiddenDetached()
	return cmd.Run() == nil
}
