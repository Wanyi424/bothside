// bothside 的程序入口。bothside 只在 Windows 上运行。
package main

import (
	"flag"
	"os"

	"bothside/internal/app"
	"bothside/internal/elevated"
	"bothside/internal/i18n"
	"bothside/internal/install"
	"bothside/web"
)

// version 在构建时通过 -ldflags "-X main.version=..." 写入。
var version = "dev"

func main() {
	lang := i18n.System()
	background := flag.Bool("background", false, lang.T("开机自启时使用：启动后不打开浏览器", "Start without opening the browser"))
	elevatedTask := flag.String("elevated-task", "", lang.T("（内部使用）以管理员身份执行任务文件", "Run a task file as administrator (internal use)"))
	uninstall := flag.Bool("uninstall", false, lang.T("卸载 bothside", "Uninstall bothside"))
	flag.Parse()

	var err error
	switch {
	case *elevatedTask != "":
		// 由 bothside 自己以管理员身份启动，执行完就退出，不显示托盘也不开网页服务。
		err = elevated.RunTaskFile(*elevatedTask)
	case *uninstall:
		err = install.Uninstall()
	default:
		err = app.Run(app.Options{
			Background: *background,
			Version:    version,
			Static:     web.Files(),
		})
	}
	if err != nil {
		os.Exit(1)
	}
}
