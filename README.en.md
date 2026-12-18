<p align="center">
  <a href="README.md">简体中文</a> · <strong>English</strong>
</p>

<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/brand-dark.png">
    <img alt="bothside" src="docs/images/brand-light.png" width="448">
  </picture>
</h1>

<p align="center">
  <strong>A visual sync manager for Mutagen</strong>
</p>

<p align="center">
  Sync folders on your Windows PC or across Macs, Linux servers, and Docker containers. Manage sync tasks, track transfers, and review file conflicts in one place.<br>
  Use your existing SSH configuration or connect to remote devices over Tailscale.
</p>

<p align="center">
  <a href="https://wanyi424.github.io/bothside/"><strong>Try the demo</strong></a> ·
  <a href="https://github.com/Wanyi424/bothside/releases/download/v0.6.0/bothside-setup-0.6.0.exe"><strong>Download v0.6.0 (Windows x64)</strong></a> · <a href="https://github.com/Wanyi424/bothside/releases/tag/v0.6.0">Release notes</a> · <a href="#quick-start">Quick start</a> · <a href="#faq">FAQ</a>
</p>

<picture>
  <source media="(max-width: 540px) and (prefers-color-scheme: dark)" srcset="docs/images/en/mobile-dark.png">
  <source media="(max-width: 540px)" srcset="docs/images/en/mobile-light.png">
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/en/desktop-dark.png">
  <img src="docs/images/en/desktop-light.png" alt="The bothside dashboard shows Design-kit syncing to a Mac, two conflicts in Project-Docs, and a paused archive task." width="100%">
</picture>

Available in [English and Simplified Chinese](#language-settings). The [interactive demo](https://wanyi424.github.io/bothside/) uses sample data and never connects to real devices or accesses your files. Switch scenarios in **Settings → Demo scenes**. Reload to reset the tasks. Use sample passwords only.

## Quick start

1. Run `bothside-setup-0.6.0.exe` on Windows. The installer includes Mutagen and opens the dashboard at `http://127.0.0.1:27820/`. You can sync two local folders without SSH or Tailscale.
2. Create two empty folders, such as `D:\Work\Ideas` and `E:\Mirror\Ideas`. Select **Create your first sync task** or, if you already have a task, **New sync**. Choose **This PC** on both sides. Select a folder on each side or paste its full path.
3. Review the task name, sync mode, and ignore rules. For a code project, you may want to ignore generated folders such as `node_modules` and `dist`. Select **Create sync**.
4. Create `hello.txt` in the left folder. When it appears in the right folder, edit the copy on the right. In the default **Two-way (safe)** mode, your edit will appear on the left.

> [!IMPORTANT]
> Deletions can sync too. Before syncing existing files, back them up outside both folders. To stop syncing and keep the files on both sides, open the task menu and select **Remove sync**.

<details>
<summary>Choose folders on Windows and macOS</summary>

<img src="docs/images/en/new-sync.png" alt="The New sync dialog pairs the Ideas folder on a Windows PC with the Ideas folder on a Mac in safe two-way mode." width="100%">

</details>

### Add a device

Use the device tabs to filter tasks. **This PC only** shows tasks with both folders on the Windows PC. To save a device, select **Manage connections → Add connection**. On a small screen, select **Connections → Add**. You can also add a device from either side of the **New sync** dialog.

| Connection | What you need |
| --- | --- |
| SSH config | Choose a `Host` alias from `~/.ssh/config` on Windows. Make sure you can connect without entering a password. |
| Manual | Enter the hostname or IP address, port, and username. Verify the host fingerprint with the device administrator. Use an existing SSH key or let bothside set one up. Automatic setup uses the remote account password once to install the public key and never saves the password. |
| Tailscale | Connect to [Tailscale](https://tailscale.com/download), choose a Mac or Linux host on the same Tailscale network, and set up SSH access. |
| Docker | Choose a running Linux container in the current Docker context. The container needs `sh` and basic file utilities. Your account must be able to read and write the target folder. |

On a Mac, turn on [Remote Login](https://support.apple.com/en-us/guide/mac-help/mchlp1066/mac) in **System Settings → General → Sharing**. You can also sync two remote folders. See the Mutagen guides for [SSH](https://mutagen.io/documentation/transports/ssh/) and [Docker](https://mutagen.io/documentation/transports/docker/).

<details>
<summary>Manage multiple devices</summary>

<img src="docs/images/en/connections.png" alt="The connections list shows 16 remote devices. The selected Linux server has two tasks, one with conflicts and one paused." width="100%">

</details>

### Choose a sync mode

| Mode | What happens to your files |
| --- | --- |
| Two-way (safe) · Default | Changes sync in both directions. If Mutagen can’t resolve a conflict safely, it keeps both versions for you to review. |
| Two-way (prefer left) | Changes sync in both directions. If they conflict, the left side takes priority, even if the file was deleted there. |
| One-way (safe) | Changes sync from left to right. Files created or edited on the right are protected. Files deleted only on the right are restored from the left. |
| One-way mirror | The right folder mirrors the left. Edits on the right are overwritten and files that exist only on the right are deleted. |

Check the folder order before you confirm **Two-way (prefer left)** or **One-way mirror**. See [Mutagen’s sync modes](https://mutagen.io/documentation/synchronization/#modes) for details.

## Troubleshoot a connection

In **Manage connections**, search by name, address, or alias. Select the issue count to show only devices with connection problems. Choose **Tasks**, **Details**, or **Diagnostics**. The same tab stays open as you switch devices. Select **Test connection** to run a check and inspect the results in **Activity**. A device without an active session or a recent test may show **Not checked**.

- **Managing connections** — Add, rename, and remove connections or configure SSH access on the Windows PC running bothside. Remove any tasks using a connection before you remove it. Removing a connection keeps the files and existing SSH keys.
- **Remote access** — In **Settings → Remote access**, set a password and enable **Allow access over Tailscale**. Signed-in users can test saved connections and manage their sync tasks. Only share access with people you trust.
- **SSH from Mac to Windows** — Enable this separately if you want to sign in to Windows from your Mac. Windows may ask for administrator approval. To open the original Windows and Mac setup wizard, select **Advanced** in the lower-left corner of **Manage connections**.

<details>
<summary>Inspect a connection test in Activity</summary>

<img src="docs/images/en/activity.png" alt="The Activity panel shows the Tailscale check, SSH tests in both directions, step durations, and terminal output." width="100%">

</details>

Press <kbd>/</kbd> to search, <kbd>↑</kbd> or <kbd>↓</kbd> to switch tasks, and <kbd>N</kbd> to create a sync task.

## Upgrade from the Windows and Mac version

Let syncing finish, quit bothside from the Windows system tray, then run the new installer. Sign in again on any remote browsers. The Windows installer is unsigned. Download it from this repository’s [GitHub Releases](https://github.com/Wanyi424/bothside/releases).

The upgrade preserves your settings and Mutagen sessions. Before saving the new configuration format for the first time, bothside backs up the old settings to `%APPDATA%\bothside\config.yaml.v1.bak`. It leaves any existing backup intact. Older versions can’t read format version 2. To roll back, save a copy of the current configuration and restore the old backup. Back up your synced files separately.

<details>
<summary>Install and connect two computers with v0.4.1</summary>

**Install on Windows**

[**Download bothside v0.4.1 (Windows x64)**](https://github.com/Wanyi424/bothside/releases/download/v0.4.1/bothside-setup-0.4.1.exe) · [Release notes](https://github.com/Wanyi424/bothside/releases/tag/v0.4.1) · [Build from source](#getting-involved)

Run `bothside-setup-0.4.1.exe`. The installer includes Mutagen and opens the setup wizard in your browser on first launch. Download the unsigned Windows installer from this repository’s [Releases](https://github.com/Wanyi424/bothside/releases).

If bothside is running, quit it from the system tray before installing.

**Connect the two computers**

1. **Set an access password on Windows.** You need it when you open the panel from the Mac. The local address is `http://127.0.0.1:27820/`.
2. **Turn on Remote Login on the Mac.** Open **System Settings → General → Sharing → [Remote Login](https://support.apple.com/en-us/guide/mac-help/mchlp1066/mac)** and allow the Mac account you want to use.
3. **Finish the wizard on Windows.** Choose your Mac and enter your username (run `whoami` in Terminal on the Mac to see it). Follow the prompts to set up SSH login in both directions and start the sync service. Confirm the administrator prompt on Windows when it appears.

In **设置 → 远程访问** (Settings → Remote access), copy **访问地址** (the panel URL). Open it on your Mac and bookmark it. When you’re away, keep the Windows PC on and awake, leave bothside running, and keep both computers connected to Tailscale.

<img src="docs/images/sync-light.png" alt="The original Windows and Mac dashboard in v0.4.1, available in Chinese." width="100%">

</details>

## Language settings

- **Installation and uninstallation** use your Windows display language.
- **The system tray** follows Windows by default. Right-click the bothside icon and select **Language → English** or **简体中文**. The change takes effect immediately and persists across restarts. Select **Use Windows display language** to restore the default.
- **The dashboard** initially follows your browser language. Use the language button in the top bar, on the sign-in screen, or in the setup wizard. Each browser remembers its own choice independently of the system tray.

## FAQ

<details>
<summary><strong>What if I edit the same file on both devices?</strong></summary>

In the default [two-way safe mode](https://mutagen.io/documentation/synchronization/#modes), Mutagen keeps both versions if you make conflicting edits. Open **Issues** in the task. Back up both versions outside the synced folders, merge them in your editor, and save the result at the same path on both devices. Then select **Check again**.

</details>

<details>
<summary><strong>Why can't I access the Desktop or Documents folder on my Mac?</strong></summary>

First make sure Remote Login allows your account to connect. If ordinary folders sync but these show a permission error, check the details next to **Remote Login** on the Mac. Only turn on **Allow full disk access for remote users** if you really need the protected folders.

</details>

<details>
<summary><strong>Does File activity show every transfer?</strong></summary>

The dashboard keeps the last 100 transfers it observed for each task while the page was open. Reloading clears this list. Small files can finish transferring between updates. To verify the result, check the task status and the **Issues** tab if it appears.

</details>

<details>
<summary><strong>What is the difference between closing the page, quitting, and uninstalling?</strong></summary>

- **Closing the page** only closes the control panel. Syncing continues in the background.
- **Quitting bothside** from the system tray leaves Mutagen running by default. If you turn off **Settings → Sync service → Keep syncing when I quit bothside**, quitting stops all Mutagen sessions, including those created from the command line.
- **Uninstalling bothside** keeps your settings and SSH keys. Quit bothside from the system tray, then remove it in Windows **Settings → Apps**.

</details>

## Community

Special thanks to the [LINUX DO](https://linux.do/) community for sharing knowledge and supporting open source.

## Getting involved

The [Go backend](internal/server/) provides the control panel API and real-time events. The [frontend](web/) uses React, TypeScript, and Vite, and is embedded in the Windows program at build time. [Mutagen](https://mutagen.io/documentation/synchronization/) handles file transfers.

Building under WSL or Linux requires Git, Go 1.27.5+, Node.js 24+, npm, `curl`, and `unzip`.

```bash
git clone https://github.com/Wanyi424/bothside.git
cd bothside
VERSION=dev ./scripts/package.sh    # produces build/bothside-setup-dev.exe
go test ./internal/...              # run the Go tests
```

<details>
<summary><strong>Packaging, local Mutagen builds, and WSL</strong></summary>

- The [packaging script](scripts/package.sh) downloads the Windows AMD64 build of [Mutagen 0.18.1](https://github.com/mutagen-io/mutagen/releases/tag/v0.18.1) by default. Set `MUTAGEN_DIR` to use an extracted copy instead.
- Run `./scripts/build.sh` to compile the main program only. When you run `build/bothside.exe` directly for development, put `mutagen.exe` and `mutagen-agents.tar.gz` next to it.
- The installer depends on the embedded files in `cmd/bothside-setup/payload/`. Run the packaging script once before the first `go vet ./...`.
- [web/.npmrc](web/.npmrc) disables npm command shims to avoid file permission problems on Windows drives mounted in WSL. The build script calls TypeScript and Vite directly with Node.js.

```bash
MUTAGEN_DIR=/path/to/mutagen VERSION=dev ./scripts/package.sh
```

</details>

Feel free to [open an issue or suggest an improvement](https://github.com/Wanyi424/bothside/issues). When you report a problem, include both operating system versions, the steps to reproduce the problem, and the relevant error messages. Remove usernames, device addresses, and private paths from any **Activity** output you share.

[Design document (Chinese)](docs/design.md) · [Build script](scripts/build.sh) · [Packaging script](scripts/package.sh)

## License

bothside is licensed under [GNU AGPL-3.0](LICENSE). The [Mutagen 0.18.1](https://github.com/mutagen-io/mutagen/tree/v0.18.1) bundled with the installer is a separate program covered by its [upstream license](https://github.com/mutagen-io/mutagen/blob/v0.18.1/LICENSE). `THIRD-PARTY-NOTICES.txt` in the installation folder lists the licenses of third-party components.
