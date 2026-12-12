// Package web 把编译好的控制面板页面嵌进 bothside 程序。
// 页面源码在 src/ 里，用 scripts/build.sh 编译到 dist/ 后再编译后端。
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Files 返回页面文件，根目录对应 dist 文件夹。
func Files() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // 只有 "dist" 写错时才会发生
	}
	return sub
}
