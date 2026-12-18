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

	"bothside/internal/i18n"
	"bothside/internal/icon"
	"bothside/internal/mutagen"
	"bothside/internal/winsys"
)

const (
	// InstanceName 是 bothside 防止重复运行用的互斥量名称，用来判断 bothside 是否正在运行。
	InstanceName = `Local\bothside-single-instance`
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\bothside`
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
	lang := i18n.System()
	dir := Dir()
	title := lang.T("bothside 安装程序", "bothside Setup")
	if !winsys.Confirm(title, installPrompt(lang, version, dir)) {
		return nil
	}
	if Running() {
		return fail(title, lang.T(
			"bothside 正在运行。请先从系统托盘退出 bothside，再重新运行安装程序。",
			"bothside is running. Quit bothside from the system tray, then run the installer again."))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fail(title, lang.F("无法创建安装文件夹：%v", "Could not create the installation folder: %v", err))
	}
	if err := installPayload(payload, dir, lang); err != nil {
		return fail(title, lang.F(
			"%v\n\n如果安装目录中的 Mutagen 仍在运行，请先停止同步服务，再重试。",
			"%v\n\nIf Mutagen is running from this folder, stop the sync service and try again.", err))
	}
	icoPath := filepath.Join(dir, "bothside.ico")
	if err := os.WriteFile(icoPath, icon.ICO(icon.Normal), 0o644); err != nil {
		return fail(title, lang.F("无法写入图标：%v", "Could not save the application icon: %v", err))
	}
	exe := filepath.Join(dir, "bothside.exe")
	if err := createShortcut(exe, icoPath, lang); err != nil {
		return fail(title, lang.F("无法创建开始菜单快捷方式：%v", "Could not create the Start menu shortcut: %v", err))
	}
	if err := registerUninstall(dir, exe, icoPath, version); err != nil {
		return fail(title, lang.F("无法写入卸载信息：%v", "Could not register the uninstaller: %v", err))
	}
	if err := exec.Command(exe).Start(); err != nil {
		return fail(title, lang.F("安装完成，但启动 bothside 失败：%v\n\n可以从开始菜单打开 bothside。",
			"Installation finished, but bothside could not start: %v\n\nTry opening bothside from the Start menu.", err))
	}
	return nil
}

func installPrompt(lang i18n.Lang, version, dir string) string {
	return lang.F(
		"要将 bothside %s 安装到以下文件夹吗？\n\n%s\n\n安装完成后将自动打开控制面板，可以直接新建同步任务。",
		"Install bothside %s in this folder?\n\n%s\n\nThe dashboard will open when installation finishes so you can create your first sync task.",
		version, dir)
}

func fail(title, msg string) error {
	_ = winsys.Alert(title, msg)
	return errors.New(msg)
}

// 安装器只嵌入指定文件。同版本的 mutagen.exe 可能正被同步服务占用，
// 但它的版本不能说明辅助程序包已经安装，首次安装和修复都要写入辅助程序包。
func installPayload(payload fs.FS, dir string, lang i18n.Lang) error {
	files, err := fs.ReadDir(payload, ".")
	if err != nil {
		return fmt.Errorf(lang.T("无法读取安装包：%w", "Could not read the installation package: %w"), err)
	}
	for _, file := range files {
		name := file.Name()
		target := filepath.Join(dir, name)
		if name == "mutagen.exe" && sameMutagen(target) {
			continue
		}
		if err := copyFromFS(payload, name, target); err != nil {
			return fmt.Errorf(lang.T("无法写入 %s：%w", "Could not write %s: %w"), target, err)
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

func createShortcut(exe, ico string, lang i18n.Lang) error {
	description := lang.T("使用 bothside 管理 Mutagen 文件同步", "Manage Mutagen sync tasks with bothside")
	_, err := winsys.RunPowerShell(i18n.With(context.Background(), lang), fmt.Sprintf(`
$s = (New-Object -ComObject WScript.Shell).CreateShortcut(%s)
$s.TargetPath = %s
$s.WorkingDirectory = %s
$s.IconLocation = %s
$s.Description = %s
$s.Save()`, winsys.PSQuote(shortcutPath()), winsys.PSQuote(exe), winsys.PSQuote(filepath.Dir(exe)), winsys.PSQuote(ico), winsys.PSQuote(description)))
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
	lang := i18n.System()
	title := lang.T("卸载 bothside", "Uninstall bothside")
	if !winsys.Confirm(title, lang.T(
		"确定要卸载 bothside 吗？\n\n配置文件和 SSH 密钥会保留，以后重新安装可以继续使用。",
		"Uninstall bothside?\n\nYour settings and SSH keys will remain on this PC for reuse if you reinstall bothside.")) {
		return nil
	}
	if Running() {
		return fail(title, lang.T(
			"bothside 正在运行。请先从系统托盘退出 bothside，再卸载。",
			"bothside is running. Quit bothside from the system tray, then try uninstalling again."))
	}
	dir := Dir()
	mut := filepath.Join(dir, "mutagen.exe")
	var problems []string
	if daemonRunning(mut) && winsys.Confirm(title, stopPrompt(lang)) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		if _, err := winsys.RunCommand(ctx, mut, "daemon", "stop"); err != nil {
			problems = append(problems, lang.F("停止 Mutagen 同步服务失败：%v", "Could not stop Mutagen: %v", err))
		}
		cancel()
	}
	if err := winsys.SetAutostart(false); err != nil {
		problems = append(problems, lang.F("取消开机自启失败：%v", "Could not disable automatic startup: %v", err))
	}
	if err := os.Remove(shortcutPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		problems = append(problems, lang.F("删除开始菜单快捷方式失败：%v", "Could not remove the Start menu shortcut: %v", err))
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, uninstallKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
		problems = append(problems, lang.F("删除卸载信息失败：%v", "Could not remove the uninstall entry: %v", err))
	}
	msg := uninstallResult(lang, problems)
	if len(problems) > 0 {
		_ = winsys.Alert(title, msg)
	} else {
		_ = winsys.Inform(title, msg)
	}

	// 正在运行的卸载程序就在安装文件夹里，不能删除自己：退出后由 cmd 稍等片刻再删除整个文件夹。
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/c",
		fmt.Sprintf(`ping 127.0.0.1 -n 3 > nul & rmdir /s /q "%s"`, dir))
	cmd.SysProcAttr = hiddenDetached()
	if err := cmd.Start(); err != nil {
		return fail(title, lang.F("无法清理安装目录 %s：%v", "Could not remove the installation folder %s: %v", dir, err))
	}
	return nil
}

func stopPrompt(lang i18n.Lang) string {
	return lang.T(
		"Mutagen 同步服务还在运行。是否停止它？\n\n"+
			"选「是」会停止所有同步，包括命令行创建的会话。文件和会话都会保留。\n"+
			"选「否」会继续同步，但安装目录中的 Mutagen 文件可能无法删除。",
		"Mutagen is still running. Stop the sync service?\n\n"+
			"Choose Yes to stop all syncing, including sessions created from the command line. Your files and sessions will be kept.\n"+
			"Choose No to keep syncing. Windows may then be unable to remove the Mutagen files from the installation folder.")
}

func uninstallResult(lang i18n.Lang, problems []string) string {
	msg := lang.T(
		"bothside 已卸载。\n\n以下内容会保留：\n"+
			"· 配置文件（%APPDATA%\\bothside）\n"+
			"· 本机和远程设备上的 SSH 密钥及配置\n"+
			"· 已配置的 Windows 防火墙规则（如 bothside-panel），可由管理员在「高级安全 Windows Defender 防火墙」中删除。",
		"bothside has been uninstalled.\n\nThe following items are kept:\n"+
			"• Settings in %APPDATA%\\bothside\n"+
			"• SSH keys and configuration on this PC and remote devices\n"+
			"• Windows Firewall rules such as bothside-panel, if configured. An administrator can remove them in Windows Defender Firewall with Advanced Security.")
	if len(problems) > 0 {
		msg += lang.T("\n\n以下步骤没有完成：\n", "\n\nSome steps could not be completed:\n") + strings.Join(problems, "\n")
	}
	return msg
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
