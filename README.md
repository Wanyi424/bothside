<p align="center">
  <strong>简体中文</strong> · <a href="README.en.md">English</a>
</p>

<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/brand-dark.png">
    <img alt="bothside" src="docs/images/brand-light.png" width="448">
  </picture>
</h1>

<p align="center">
  <strong>Mutagen 的可视化同步管理工具。</strong>
</p>

<p align="center">
  在本机、Mac、Linux 服务器和 Docker 容器之间同步文件。直观地管理同步任务、查看传输进度、排查文件冲突。<br>
  支持已有 SSH 配置，也可以通过 Tailscale 连接远程设备。
</p>

<p align="center">
  <a href="https://wanyi424.github.io/bothside/"><strong>在线体验</strong></a> ·
  <a href="https://github.com/Wanyi424/bothside/releases/download/v0.6.0/bothside-setup-0.6.0.exe"><strong>下载 v0.6.0（Windows x64）</strong></a> · <a href="https://github.com/Wanyi424/bothside/releases/tag/v0.6.0">版本说明</a> · <a href="#快速开始">快速开始</a> · <a href="#常见问题">常见问题</a>
</p>

<picture>
  <source media="(max-width: 540px) and (prefers-color-scheme: dark)" srcset="docs/images/zh/mobile-dark.png">
  <source media="(max-width: 540px)" srcset="docs/images/zh/mobile-light.png">
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/zh/desktop-dark.png">
  <img src="docs/images/zh/desktop-light.png" alt="同步面板中 Design-kit 正在传往 Mac，项目文档有两处冲突，Archive 已暂停。" width="100%">
</picture>

支持[简体中文和英文](#界面语言)。[在线体验](https://wanyi424.github.io/bothside/)使用模拟数据，不会连接真实设备或读写文件。可在「设置 → 演示场景」切换场景，刷新页面会重置演示任务。请勿输入真实密码。

## 快速开始

1. 运行 `bothside-setup-0.6.0.exe`。安装包内含 Mutagen，安装完成后会自动打开本机面板 `http://127.0.0.1:27820/`。本机目录之间同步无需 SSH 或 Tailscale。
2. 先建两个空目录，例如 `D:\Work\Ideas` 和 `E:\Mirror\Ideas`。首次使用点「新建第一个同步任务」，已有任务时点「新建同步」。两端都选本机，分别选择目录或粘贴绝对路径。
3. 核对任务名称、方向和忽略规则。代码项目可以忽略 `node_modules`、`dist` 等生成目录。点击「创建同步」。
4. 在左侧目录新建 `hello.txt`，等文件出现在右侧目录后，打开右侧的文件并修改一行。使用默认的安全双向模式时，改动会传回左侧。

> [!IMPORTANT]
> 删除也会同步。首次连接已有文件的目录前，请在同步范围外备份。要保留文件并解除同步，请用任务菜单里的「移除同步」。

<details>
<summary>查看 Windows 与 Mac 之间的新建同步示例</summary>

<img src="docs/images/zh/new-sync.png" alt="在新建同步窗口选择 Windows 和 Mac 上的 Ideas 文件夹，使用安全双向模式。" width="100%">

</details>

### 添加设备

顶栏的设备标签筛选任务。「仅本机」只显示两个目录都在本机的任务。点「管理连接 → 添加连接」保存设备，也可以在新建任务时从任意一侧添加。

| 连接方式 | 准备工作 |
| --- | --- |
| 已有 SSH | 在 Windows 的 `~/.ssh/config` 中选择具体的 Host 别名，确保该别名支持免密登录。 |
| 手动填写 | 填主机、端口和登录用户。向设备管理员核对主机指纹。可沿用已有的 SSH 密钥。开启自动配置后，bothside 仅在安装公钥时使用远程账户的登录密码，不会保存密码。 |
| Tailscale | 按需安装并连接 [Tailscale](https://tailscale.com/download)，选择同一网络中的 macOS 或 Linux 主机，再配置 SSH 登录。 |
| Docker | 选择当前 Docker 上下文中运行的 Linux 容器。容器需要支持 `sh` 和基础文件命令，并允许当前用户读写目标目录。 |

Mac 在「系统设置 → 通用 → 共享」中开启[远程登录](https://support.apple.com/zh-cn/guide/mac-help/mchlp1066/mac)。两端也可以都是远程目录。传输细节见 Mutagen 的 [SSH](https://mutagen.io/documentation/transports/ssh/) 和 [Docker](https://mutagen.io/documentation/transports/docker/) 文档。

<details>
<summary>查看多设备连接管理示例</summary>

<img src="docs/images/zh/connections.png" alt="管理连接窗口列出 16 台远程设备，右侧显示 dev-server 的两个关联任务。" width="100%">

</details>

### 选择同步模式

| 模式 | 文件如何变化 |
| --- | --- |
| 安全双向（默认） | 双向同步。无法自动解决的冲突会保留两端版本，等待手动处理。 |
| 双向 · 左侧优先 | 冲突时采用左侧的改动，包含删除。 |
| 安全单向 | 从左向右同步，保留右侧新增或修改的文件。仅在右侧删除的文件会从左侧恢复。 |
| 单向镜像 | 右侧与左侧保持一致。右侧的改动会被覆盖，右侧独有的文件会被删除。 |

选择左侧优先或镜像时，先核对两端顺序，再确认创建。详情见 [Mutagen 同步模式](https://mutagen.io/documentation/synchronization/#modes)。

## 连接诊断

在「管理连接」里按名称、地址或别名查找，或点击异常数量筛选设备。切换左侧设备时，右侧保留当前栏目。点击「测试连接」查看检测结果和操作记录。没有活动会话或检测记录的设备可能暂时显示「待检测」。

- 只在 Windows 本机添加、编辑、移除连接和配置 SSH 授权。移除连接前，先处理仍引用它的任务。移除连接不会删除文件，也不会撤销既有密钥。
- 需要远程查看时，在「设置 → 远程访问」设置密码并启用 Tailscale 面板。已登录的远程用户可查看、检测并操作保存连接上的同步任务。只向可信用户提供面板访问权限。
- 从 Mac 回连 Windows 是独立选项。启用时可能需要 Windows 管理员确认。原双机向导保留在「管理连接」左下角的高级设置中。

<details>
<summary>查看「活动」中的连接检测记录</summary>

<img src="docs/images/zh/activity.png" alt="活动抽屉展示 Tailscale 检查、双向 SSH 测试、各步骤耗时和终端输出。" width="100%">

</details>

按 <kbd>/</kbd> 搜索任务，按 <kbd>↑</kbd> 或 <kbd>↓</kbd> 切换任务，按 <kbd>N</kbd> 新建同步。

## 从双机版升级

等同步完成后，从 Windows 系统托盘退出旧版 bothside，再运行新版安装包。远程浏览器需要重新登录。安装包未做 Windows 代码签名，请从本仓库的 [GitHub Releases](https://github.com/Wanyi424/bothside/releases) 下载。

保留旧配置和原 Mutagen 会话。第一次写入新格式前，程序会把旧配置另存到 `%APPDATA%\bothside\config.yaml.v1.bak`，已有备份会保留。旧版程序无法读取格式版本 2。需要回退时，先保留当前配置，再使用旧版备份。备份只含面板配置，任务文件应另行备份。

<details>
<summary>已发布的 v0.4.1 双机版安装和连接步骤</summary>

**在 Windows 上安装**

[**下载 bothside v0.4.1（Windows x64）**](https://github.com/Wanyi424/bothside/releases/download/v0.4.1/bothside-setup-0.4.1.exe) · [版本说明](https://github.com/Wanyi424/bothside/releases/tag/v0.4.1) · [从源码构建](#参与开发)

运行 `bothside-setup-0.4.1.exe`，安装后浏览器会自动打开控制面板，首次使用时进入设置向导。安装包已包含 Mutagen。当前版本未做 Windows 代码签名，请从本仓库的 [Releases](https://github.com/Wanyi424/bothside/releases) 下载。

安装前，请先从系统托盘退出正在运行的旧版 bothside。

**连接两台电脑**

1. **在 Windows 上设置访问密码。** 从 Mac 打开面板时会用到它。本机默认地址为 `http://127.0.0.1:27820/`。
2. **在 Mac 上开启远程登录。** 打开「系统设置 → 通用 → 共享 → [远程登录](https://support.apple.com/zh-cn/guide/mac-help/mchlp1066/mac)」，允许你要使用的 Mac 账户登录。
3. **回到 Windows 完成向导。** 选择 Mac 并填写登录用户名（在 Mac 终端运行 `whoami` 可查看）。按提示配置双向 SSH 登录并启动同步服务。需要管理员权限时，在 Windows 上确认。

在 bothside 的「设置 → 远程访问」里复制**访问地址**，用 Mac 浏览器打开并收藏。出门只带 Mac 时，让 Windows 保持开机、不要睡眠，确保 bothside 在运行，两台电脑都连着 Tailscale。

<img src="docs/images/sync-light.png" alt="v0.4.1 双机版同步面板" width="100%">

</details>

## 界面语言

- **安装和卸载**默认跟随当前用户的 Windows 显示语言。
- **系统托盘**默认跟随 Windows。右键点击 bothside 图标，在「语言」中选择「简体中文」或「English」。选择立即生效，重启后保留。选择「跟随 Windows」即可恢复默认。
- **网页面板**首次打开时跟随浏览器语言。点击顶栏、登录页或设置向导中的语言按钮即可切换。每个浏览器单独记住选择，不影响托盘。

## 常见问题

<details>
<summary><strong>两台电脑改了同一个文件，哪一份会留下？</strong></summary>

新建任务默认使用 Mutagen 的 [two-way-safe 模式](https://mutagen.io/documentation/synchronization/)。如果两边在同步前把同一个文件改成不同内容，两份都会保留。打开该任务的「待处理」查看冲突，先把两个版本备份到共享目录之外，再将合并好的内容放到两端的同一路径。两边一致后可以点「重新检查」。

</details>

<details>
<summary><strong>Mac 上的「桌面」或「文稿」无法访问怎么办？</strong></summary>

先确认远程登录允许当前账户访问。如果普通文件夹可以同步，只有这些目录提示权限不足，再检查 Mac「远程登录」旁的详情。只在确实需要访问受保护目录时，才考虑开启「允许远程用户完全磁盘访问」。

</details>

<details>
<summary><strong>「文件动态」会保存所有传输历史吗？</strong></summary>

面板为每个同步任务保留本页打开期间观察到的最近 100 条记录，刷新页面后清空。传输很快的小文件可能在两次状态更新之间完成。需要确认同步结果时，请查看目录状态和「待处理」。

</details>

<details>
<summary><strong>关闭网页、退出程序和卸载有什么区别？</strong></summary>

- **关闭网页**只关闭控制面板，后台继续同步。
- **从托盘退出 bothside** 默认让 Mutagen 继续同步。关闭「设置 → 同步服务 → 退出面板后继续同步」后，退出时将停止所有 Mutagen 会话，包括命令行创建的会话。
- **卸载**前先从托盘退出，再到 Windows「设置 → 应用」中卸载 bothside。配置文件和 SSH 密钥会保留。

</details>

## 社区支持

感谢 [LINUX DO](https://linux.do/) 社区和各位佬友的分享与支持。

[LINUX DO](https://linux.do/) · 真诚、友善、团结、专业，共建你我引以为荣之社区。

## 参与开发

[Go 后端](internal/server/) 提供控制面板接口和实时事件。[前端](web/) 使用 React、TypeScript 和 Vite，构建时嵌入 Windows 程序。文件同步由 [Mutagen](https://mutagen.io/documentation/synchronization/) 执行。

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
