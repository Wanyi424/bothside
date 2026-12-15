<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/brand-dark.png">
    <img alt="bothside" src="docs/images/brand-light.png" width="448">
  </picture>
</h1>

<p align="center">
  <strong>Windows 与 Mac 文件夹双向同步</strong>
</p>

<p align="center">
  <a href="https://github.com/Wanyi424/bothside/releases/download/v0.4.1/bothside-setup-0.4.1.exe"><strong>下载 Windows 版</strong></a> · <a href="#快速开始">快速开始</a> · <a href="#常见问题">常见问题</a>
</p>

<p align="center">
  <picture>
    <source media="(max-width: 540px) and (prefers-color-scheme: dark)" srcset="docs/images/mobile-dark.png">
    <source media="(max-width: 540px)" srcset="docs/images/mobile-light.png">
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/sync-dark.png">
    <img src="docs/images/sync-light.png" alt="bothside 控制面板，设计目录正在传输，项目文档有两个冲突，归档目录已暂停" width="100%">
  </picture>
</p>

在 Windows 上写代码，切到 Mac 用 Xcode 编译。你在 Xcode 里改过的工程配置，也会同步回 Windows。设计稿、照片和文档都可以这样同步，文件夹各自留在原来的位置。

**bothside 只装在 Windows 上**，常驻系统托盘。两台电脑都能用浏览器查看进度、排查文件冲突、测试双向 SSH 登录。关掉网页，文件照常同步。

## 快速开始

当前测试版支持 **一台 Windows x64 电脑和一台 Mac**。请在两台电脑上安装 [Tailscale](https://tailscale.com/download)，用同一个账号登录。Mac 无需单独安装 bothside 或 Mutagen。

### 在 Windows 上安装

[**下载 bothside v0.4.1（Windows x64）**](https://github.com/Wanyi424/bothside/releases/download/v0.4.1/bothside-setup-0.4.1.exe) · [版本说明](https://github.com/Wanyi424/bothside/releases/tag/v0.4.1) · [从源码构建](#参与开发)

运行 `bothside-setup-0.4.1.exe`，安装后浏览器会自动打开控制面板，首次使用时进入设置向导。安装包已包含 Mutagen。当前版本未做 Windows 代码签名，请从本仓库的 [Releases](https://github.com/Wanyi424/bothside/releases) 下载。

从旧版升级时，请先从系统托盘退出 bothside，再安装新版。安装会保留已有配置。

### 连接两台电脑

1. **在 Windows 上设置访问密码。** 从 Mac 打开面板时会用到它。本机默认地址为 `http://127.0.0.1:27820/`。
2. **在 Mac 上开启远程登录。** 打开「系统设置 → 通用 → 共享 → [远程登录](https://support.apple.com/zh-cn/guide/mac-help/mchlp1066/mac)」，允许你要使用的 Mac 账户登录。
3. **回到 Windows 完成向导。** 选择 Mac 并填写登录用户名（在 Mac 终端运行 `whoami` 可查看）。按提示配置双向 SSH 登录并启动同步服务。需要管理员权限时，在 Windows 上确认。

在 bothside 的「设置 → 远程访问」里复制**访问地址**，用 Mac 浏览器打开并收藏。出门只带 Mac 时，让 Windows 保持开机、不要睡眠，确保 bothside 在运行，两台电脑都连着 Tailscale。

## 第一次同步

建议先用两个空文件夹试一次。比如，把 Windows 的 `D:\Work\Ideas` 和 Mac 的 `~/Documents/Ideas` 配成一对。

> [!IMPORTANT]
> **删除也会同步。** 两边都有文件时，首次同步会合并内容，请先独立备份。想停止同步并保留两边的文件，请在目录菜单里选「移除共享」。

1. 点击「共享目录」旁的 **＋**，分别选择两边的文件夹。可以直接粘贴路径，也可以在面板里新建文件夹。
2. 确认共享名称。如果同步的是代码项目，可先在「忽略规则」里加入 `node_modules`、`dist` 等本地生成的目录。
3. 点击「创建共享」。在 Windows 文件夹里新建 `hello.txt`，等 Mac 收到后修改一行并保存，再回到 Windows 查看变化。

![添加共享时，在左右两栏分别选择 Windows 和 Mac 的 Ideas 文件夹](docs/images/add-share.png)

在共享目录页，按 <kbd>/</kbd> 搜索名称或路径，按 <kbd>↑</kbd> <kbd>↓</kbd> 切换目录，按 <kbd>N</kbd> 添加共享。

## 连接诊断

文件能同步，Mac 却登录不了 Windows？点击顶部的设备名称，选择「测试连接」。两个方向各有一条 SSH 命令，可直接复制到对应电脑的终端。

| 检查方向 | 用途 | 失败时先检查 |
| --- | --- | --- |
| Windows → Mac | 读写 Mac 上的共享目录 | Mac 是否在线、是否允许当前账户远程登录 |
| Mac → Windows | 从 Mac 登录 Windows 终端 | 「连接详情」里的 Windows SSH 服务和防火墙状态 |

如果 Windows 无法登录 Mac，回连测试会显示「未检测」。请先恢复 Windows 到 Mac 的连接，再重新测试。打开「活动」并选中某个步骤，就能单独查看或复制这一步的终端输出。

![活动抽屉展示 Tailscale 检查、两个方向的 SSH 登录、各步耗时和终端输出](docs/images/activity.png)

## 常见问题

<details>
<summary><strong>两台电脑改了同一个文件，哪一份会留下？</strong></summary>

新建共享默认使用 Mutagen 的 [two-way-safe 模式](https://mutagen.io/documentation/synchronization/)。如果两边在同步前把同一个文件改成不同内容，两份都会保留。打开目录的「待处理」查看冲突，先把两个版本备份到共享目录之外，再将合并好的内容放到两端的同一路径。两边一致后，冲突会自动消失。

</details>

<details>
<summary><strong>Mac 上的「桌面」或「文稿」无法访问怎么办？</strong></summary>

先确认远程登录允许当前账户访问。如果普通文件夹可以同步，只有这些目录提示权限不足，再检查 Mac「远程登录」旁的详情。只在确实需要访问受保护目录时，才考虑开启「允许远程用户完全磁盘访问」。

</details>

<details>
<summary><strong>「文件动态」会保存所有传输历史吗？</strong></summary>

面板为每个共享保留本页打开期间观察到的最近 100 条记录，刷新页面后清空。传输很快的小文件可能在两次状态更新之间完成。需要确认同步结果时，请查看目录状态和「待处理」。

</details>

<details>
<summary><strong>关闭网页、退出程序和卸载有什么区别？</strong></summary>

- **关闭网页**只关闭控制面板，后台继续同步。
- **从托盘退出 bothside** 会停止全部 Mutagen 同步，包括手动创建的会话。下次启动后恢复。
- **卸载**前先从托盘退出，再到 Windows「设置 → 应用」中卸载 bothside。配置文件和 SSH 密钥会保留。

</details>

## 参与开发

[Go 后端](internal/server/) 提供控制面板接口和实时事件。[前端](web/) 使用 React、TypeScript 和 Vite，构建时嵌入 Windows 程序。两台设备通过 [Tailscale](https://tailscale.com/docs/how-to/connect-to-devices) 连接，由 [Mutagen](https://mutagen.io/documentation/synchronization/) 同步文件。

在 WSL 或 Linux 下构建需要 Git、Go 1.27.5+、Node.js 24+、npm、`curl` 和 `unzip`。

```bash
git clone https://github.com/Wanyi424/bothside.git
cd bothside
VERSION=dev ./scripts/package.sh    # 生成 build/bothside-setup-dev.exe
go test ./internal/...              # 运行 Go 测试
```

<details>
<summary><strong>打包、复用本地 Mutagen 和 WSL 构建说明</strong></summary>

- [打包脚本](scripts/package.sh) 默认下载 [Mutagen 0.18.1](https://github.com/mutagen-io/mutagen/releases/tag/v0.18.1) 的 Windows AMD64 版本，也可通过 `MUTAGEN_DIR` 指定已解压的目录。
- 只编译主程序可运行 `./scripts/build.sh`。直接运行 `build/bothside.exe` 做开发测试时，请把 `mutagen.exe` 和 `mutagen-agents.tar.gz` 放在它旁边。
- 安装程序依赖 `cmd/bothside-setup/payload/` 中的嵌入文件。第一次运行 `go vet ./...` 之前，先执行一次打包脚本。
- [web/.npmrc](web/.npmrc) 关闭了 npm 的命令快捷方式，避免在 WSL 挂载的 Windows 磁盘上遇到文件权限问题。构建脚本会直接用 Node.js 调用 TypeScript 和 Vite。

```bash
MUTAGEN_DIR=/path/to/mutagen VERSION=dev ./scripts/package.sh
```

</details>

欢迎[提交问题或建议](https://github.com/Wanyi424/bothside/issues)。报告故障时，请附上两端系统版本、操作步骤和相关报错。粘贴「活动」中的输出前，请隐去用户名、设备地址和私人路径。

[设计文档](docs/design.md) · [构建脚本](scripts/build.sh) · [打包脚本](scripts/package.sh)

## 许可证

bothside 采用 [GNU AGPL-3.0](LICENSE)。安装包内的 [Mutagen 0.18.1](https://github.com/mutagen-io/mutagen/tree/v0.18.1) 是独立程序，适用[上游许可条款](https://github.com/mutagen-io/mutagen/blob/v0.18.1/LICENSE)。安装目录中的 `THIRD-PARTY-NOTICES.txt` 列出了第三方组件的许可说明。
