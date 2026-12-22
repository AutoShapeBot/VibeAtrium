#!/usr/bin/env bash
# 本地开发辅助脚本（Git Bash）。工具路径可用环境变量覆盖。
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_BIN="${GO_BIN:-/d/Program Files/go/bin}"
PG_BIN="${PG_BIN:-/d/Program Files/pgsql/bin}"
PG_DATA="${PG_DATA:-$ROOT/.data/pg}"
PG_PORT="${PG_PORT:-55432}"
DB_URL="${VIBE_DATABASE_URL:-postgres://postgres@127.0.0.1:${PG_PORT}/vibeatrium?sslmode=disable}"
export PATH="$GO_BIN:$PATH"

case "${1:-}" in
  db-start)
    "$PG_BIN/pg_ctl.exe" -D "$PG_DATA" -l "$PG_DATA/postgres.log" -o "-p $PG_PORT -c listen_addresses=127.0.0.1" start
    ;;
  db-stop)
    "$PG_BIN/pg_ctl.exe" -D "$PG_DATA" stop
    ;;
  web-build)
    (cd "$ROOT/web" && npm install --no-audit --no-fund && npm run build)
    ;;
  build)
    (cd "$ROOT" && go build -o bin/vibeatrium.exe ./cmd/server)
    ;;
  run)
    VIBE_DATABASE_URL="$DB_URL" VIBE_STORAGE_DIR="$ROOT/.data/storage" VIBE_PUBLIC_BASE_URL="${VIBE_PUBLIC_BASE_URL:-http://localhost:8080}" "$ROOT/bin/vibeatrium.exe"
    ;;
  test)
    (cd "$ROOT" && go vet ./... && go test ./...)
    ;;
  *)
    echo "用法: scripts/dev.sh {db-start|db-stop|web-build|build|run|test}"
    exit 1
    ;;
esac
