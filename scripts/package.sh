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
  src="$MUTAGEN_DIR"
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

echo "==> 编译安装程序"
cd "$root"
GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags "-H=windowsgui -s -w -X main.version=$version" \
  -o "build/bothside-setup-$version.exe" ./cmd/bothside-setup
echo "==> 完成：build/bothside-setup-$version.exe"
