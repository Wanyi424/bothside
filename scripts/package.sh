#!/usr/bin/env bash
# 制作 Windows 安装包：build/bothside-setup-<版本>.exe（见 docs/design.md 第 20 节）。
# 安装包里包含 bothside.exe、Mutagen 0.18.1 的 mutagen.exe 和 mutagen-agents.tar.gz。
#
# 用法：
#   VERSION=0.1.0 scripts/package.sh
#       从 Mutagen 的 GitHub 发布页下载官方 Windows 版（下载一次后放在 third_party/ 里重复使用）
#   MUTAGEN_DIR=/mnt/d/Program/Mutagen VERSION=0.1.0 scripts/package.sh
#       使用本机已经解压好的 Mutagen 0.18.1，不用下载
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
version="${VERSION:-dev}"
mutagen_version="0.18.1"

VERSION="$version" "$root/scripts/build.sh"

if [ -n "${MUTAGEN_DIR:-}" ]; then
  src="$(cd "$MUTAGEN_DIR" && pwd)"
else
  src="$root/third_party/mutagen-$mutagen_version"
  if [ ! -f "$src/mutagen.exe" ] || [ ! -f "$src/mutagen-agents.tar.gz" ]; then
    echo "==> 下载 Mutagen $mutagen_version"
    mkdir -p "$src"
    zip="$src/mutagen_windows_amd64_v$mutagen_version.zip"
    curl -fL --retry 5 -C - -o "$zip" \
      "https://github.com/mutagen-io/mutagen/releases/download/v$mutagen_version/mutagen_windows_amd64_v$mutagen_version.zip"
    unzip -o -q "$zip" mutagen.exe mutagen-agents.tar.gz -d "$src"
  fi
fi

echo "==> 准备安装包内容"
payload="$root/cmd/bothside-setup/payload"
mkdir -p "$payload"
cp "$root/build/bothside.exe" "$payload/"
cp "$src/mutagen.exe" "$src/mutagen-agents.tar.gz" "$payload/"
cp "$root/LICENSE" "$payload/"

# 许可说明跟随安装包。跨平台构建不执行 Windows 程序，公开发布时可在
# MUTAGEN_DIR 中附带由同一版本的 mutagen.exe legal 导出的 UTF-8 文本。
cd "$root"
{
  cat <<EOF
bothside $version
GNU Affero General Public License v3.0 (see LICENSE)
Source and build scripts: https://github.com/Wanyi424/bothside

Mutagen $mutagen_version (standalone executable and agents)
Copyright (c) 2016-present Docker, Inc.
Source: https://github.com/mutagen-io/mutagen/tree/v$mutagen_version
Licenses: MIT and Server Side Public License v1 for the SSPL enhancements
Run "mutagen.exe legal" for the complete terms and third-party notices.
EOF
  if [ -f "$src/mutagen-legal.txt" ]; then
    cat "$src/mutagen-legal.txt"
  fi

  printf '\n\n## Go standard library\n'
  cat "$(go env GOROOT)/LICENSE" "$(go env GOROOT)/PATENTS"
  modules=$(GOOS=windows GOARCH=amd64 go list -deps \
    -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' \
    ./cmd/bothside ./internal/install | sort -u)
  while read -r name mod_version dir; do
    printf '\n\n## %s %s\n' "$name" "$mod_version"
    cat "$dir/LICENSE"
    if [ -f "$dir/NOTICE" ]; then cat "$dir/NOTICE"; fi
  done <<< "$modules"

  printf '\n\n## Web interface\n'
  cat web/dist/third-party-licenses.txt
  for name in @fontsource-variable/inter @fontsource-variable/jetbrains-mono @radix-ui/colors; do
    printf '\n\n## %s\n' "$name"
    cat "web/node_modules/$name/LICENSE"
  done
} > "$payload/THIRD-PARTY-NOTICES.txt"

echo "==> 编译安装程序"
GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags "-H=windowsgui -s -w -X main.version=$version" \
  -o "build/bothside-setup-$version.exe" ./cmd/bothside-setup
echo "==> 完成：build/bothside-setup-$version.exe"
