// bothside 的程序入口。bothside 只在 Windows 上运行。
package main

import (
	"flag"
	"os"

	"bothside/internal/app"
	"bothside/internal/elevated"
	"bothside/internal/install"
	"bothside/web"
)

// version 在构建时通过 -ldflags "-X main.version=..." 写入。
var version = "dev"

func main() {
	background := flag.Bool("background", false, "开机自启时使用：启动后不打开浏览器")
	elevatedTask := flag.String("elevated-task", "", "（内部使用）以管理员身份执行任务文件")
	uninstall := flag.Bool("uninstall", false, "卸载 bothside")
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
