// bothside 的安装程序：把主程序、Mutagen、辅助程序包和许可说明装到
// %LOCALAPPDATA%\Programs\bothside，创建开始菜单快捷方式和卸载信息，然后启动 bothside。
// 安装用的文件由 scripts/package.sh 放进 payload 文件夹后再编译。
package main

import (
	"embed"
	"io/fs"
	"os"

	"bothside/internal/install"
)

// version 在构建时通过 -ldflags "-X main.version=..." 写入。
var version = "dev"

//go:embed payload/bothside.exe payload/mutagen.exe payload/mutagen-agents.tar.gz
//go:embed payload/LICENSE payload/THIRD-PARTY-NOTICES.txt
var payload embed.FS

func main() {
	files, err := fs.Sub(payload, "payload")
	if err != nil {
		os.Exit(1)
	}
	if err := install.Install(files, version); err != nil {
		os.Exit(1)
	}
}
