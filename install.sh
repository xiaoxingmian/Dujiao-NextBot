#!/usr/bin/env bash
set -Eeuo pipefail

APP_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$APP_DIR"

echo "== Dujiao-Next Telegram Bot 一键部署 =="

if ! command -v docker >/dev/null 2>&1; then
  echo "错误：未检测到 Docker。请先安装 Docker。"
  exit 1
fi
if ! docker compose version >/dev/null 2>&1; then
  echo "错误：未检测到 Docker Compose v2。"
  exit 1
fi
if [ ! -f Dockerfile ] || [ ! -f go.mod ]; then
  echo "错误：当前目录不是 Dujiao-NextBot 项目目录。"
  exit 1
fi

if [ ! -f .env ]; then
  if [ ! -f .env.example ]; then
    echo "错误：找不到 .env.example。"
    exit 1
  fi
  cp .env.example .env
  chmod 600 .env
  echo "已创建 .env 配置文件。"
fi
chmod 600 .env

set_env() {
  local key="$1"
  local value="$2"
  KEY_TO_SET="$key" VALUE_TO_SET="$value" python3 - .env <<'PY'
import os, sys
from pathlib import Path
p = Path(sys.argv[1])
key = os.environ["KEY_TO_SET"]
value = os.environ["VALUE_TO_SET"]
lines = p.read_text().splitlines() if p.exists() else []
prefix = key + "="
found = False
out = []
for line in lines:
    if line.startswith(prefix):
        if not found:
            out.append(prefix + value)
            found = True
    else:
        out.append(line)
if not found:
    out.append(prefix + value)
p.write_text("\n".join(out) + "\n")
PY
}

get_env() {
  local key="$1"
  python3 - "$key" <<'PY'
import sys
from pathlib import Path
key = sys.argv[1]
for line in Path(".env").read_text().splitlines():
    if line.startswith(key + "="):
        print(line.split("=", 1)[1])
        break
PY
}

if [ -z "$(get_env TELEGRAM_BOT_TOKEN)" ]; then
  echo
  read -r -s -p "请输入 Telegram Bot Token（输入不会显示）: " BOT_TOKEN
  echo
  if [ -z "$BOT_TOKEN" ]; then
    echo "错误：Bot Token 不能为空。"
    exit 1
  fi
  export BOT_TOKEN
  KEY_TO_SET="TELEGRAM_BOT_TOKEN" VALUE_TO_SET="$BOT_TOKEN" python3 - .env <<'PY'
import os, sys
from pathlib import Path
p=Path(sys.argv[1])
key=os.environ["KEY_TO_SET"]; value=os.environ["VALUE_TO_SET"]
lines=p.read_text().splitlines()
prefix=key+"="
out=[]; found=False
for line in lines:
    if line.startswith(prefix):
        if not found: out.append(prefix+value); found=True
    else: out.append(line)
if not found: out.append(prefix+value)
p.write_text("\n".join(out)+"\n")
PY
  unset BOT_TOKEN
fi

if [ -z "$(get_env MALL_BASE_URL)" ]; then
  set_env MALL_BASE_URL "https://6997702.org"
fi
set_env DATABASE_PATH "/app/data/bot.db"

if [ ! -f docker-compose.yml ] && [ ! -f compose.yml ]; then
  echo "错误：找不到 Docker Compose 配置文件。"
  exit 1
fi

echo
echo "正在构建并启动 Bot……"
docker compose up -d --build

echo
echo "部署命令已执行。容器状态："
docker compose ps

echo
echo "最近日志（按 Ctrl+C 退出日志查看，不会停止 Bot）："
docker compose logs --tail=50 -f
