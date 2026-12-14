# bothside

在一台 Windows 电脑和一台 Mac 之间双向共享任意目录，并通过一个网页控制面板管理同步和两个方向的 SSH 远程登录。目标是让不懂代码的用户也能用起来。

> 状态：第一版功能已完成，正在测试。设计见 [docs/design.md](docs/design.md)。

## 它是怎么工作的

- bothside 装在 Windows 上，在后台运行，任务栏右下角有托盘图标。
- 控制面板是一个网页：在 Windows 上打开 `http://127.0.0.1:27820/`；在 Mac 上通过 Tailscale 打开 Windows 的地址（需要访问密码）。
- 文件同步由内置的 [Mutagen](https://mutagen.io) 完成；两台电脑之间的网络由 [Tailscale](https://tailscale.com) 提供；远程登录使用 SSH。
- Mac 上不需要安装任何软件，只需要开启"远程登录"。

## 使用

1. 在 Windows 和 Mac 上安装 Tailscale，并用同一个账号登录。
2. 运行 `bothside-setup-<版本>.exe` 安装。安装后会自动打开控制面板。
3. 按照"新手向导"一步步完成配置。
4. 在"共享目录"页添加要同步的文件夹。

卸载：在 Windows 的"设置 → 应用"里找到 bothside 卸载。配置文件和 SSH 密钥会保留。

## 开发

需要：

- Go 1.27 或更新版本
- Node.js 24 或更新版本

```bash
scripts/build.sh                    # 编译出 build/bothside.exe
VERSION=0.1.0 scripts/package.sh    # 制作安装包 build/bothside-setup-0.1.0.exe
go test ./internal/...              # 自动测试（不需要 Windows）
```

- `scripts/package.sh` 默认从 Mutagen 的 GitHub 发布页下载 0.18.1 的 Windows 版；也可以用 `MUTAGEN_DIR=/已解压的/Mutagen/文件夹` 指定本机已有的 Mutagen。
- 直接运行 `build/bothside.exe` 做开发测试时，需要把 `mutagen.exe` 和 `mutagen-agents.tar.gz`（Mutagen 0.18.1）放在它旁边。
- 安装程序的内容由 `scripts/package.sh` 放进 `cmd/bothside-setup/payload/`，所以没运行过打包脚本时，`go vet ./...` 会提示找不到这些文件，这是正常的。

### 关于 `web/.npmrc`

在 WSL 中访问 Windows 磁盘（`/mnt/d` 等）时，可能不允许修改文件权限，npm 创建命令快捷方式会失败。所以项目关闭了这一功能（`bin-links=false`），构建脚本直接用 `node` 运行 TypeScript 和 Vite。

## 许可证

[GNU AGPL-3.0](LICENSE)。修改后的版本如果分发给别人，或者通过网络提供给别人使用，必须以同样的许可证公开全部源码。

安装包里内置的 [Mutagen](https://github.com/mutagen-io/mutagen) 是独立的程序，使用它自己的许可证。
