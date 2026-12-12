#!/usr/bin/env bash
# 构建 bothside：先编译前端页面，再把页面嵌进后端，编译出 Windows 程序 build/bothside.exe。
# 用法：scripts/build.sh          （版本号默认为 dev）
#       VERSION=0.1.0 scripts/build.sh
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
version="${VERSION:-dev}"

echo "==> 编译前端页面"
cd "$root/web"
[ -d node_modules ] || npm ci
npm run build
touch dist/.gitkeep # 让 dist 文件夹在没有构建时也存在，否则后端无法编译

echo "==> 编译 Windows 程序"
cd "$root"
mkdir -p build
GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags "-H=windowsgui -s -w -X main.version=$version" \
  -o build/bothside.exe ./cmd/bothside

echo "==> 完成：build/bothside.exe"
if [ ! -f build/mutagen.exe ] || [ ! -f build/mutagen-agents.tar.gz ]; then
  echo "提醒：build/ 里还没有 mutagen.exe 和 mutagen-agents.tar.gz，同步功能不可用。"
  echo "      开发时可以从已安装的 Mutagen（0.18.1）复制过来；制作安装包请用 scripts/package.sh。"
fi
