#!/usr/bin/env bash
# MoMA 演示种子（data/seed，demoData=true）校验/灌种。
# 用法:
#   bash scripts/seed-demo.sh --check   # 校验种子完整性/边界/无密钥（不写库）
#   bash scripts/seed-demo.sh           # 通过后端 --seed-only 幂等灌种（空库）
# 不得修改既有种子口径；不得写入真实密钥。
set -Eeuo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

MODE="${1:-seed}"

if [[ "$MODE" == "--check" || "$MODE" == "check" ]]; then
  python3 scripts/contract.py seed
  echo "[seed] 校验通过：manifest demoData=true，文件齐全，演示边界完整；未写库、未修改种子。"
  exit 0
fi

if [[ "$MODE" != "seed" ]]; then
  echo "[seed] 未知参数: $MODE（支持 --check）" >&2
  exit 2
fi

if [[ -n "${MOMA_BACKEND_BIN:-}" ]]; then
  BIN="$MOMA_BACKEND_BIN"
  if [[ ! -x "$BIN" ]]; then
    echo "[seed] MOMA_BACKEND_BIN 不可执行: $BIN" >&2
    exit 1
  fi
  echo "[seed] 使用后端二进制灌种（--seed-only）"
  MOMA_SEED_ONLY=1 "$BIN" --seed-only
  exit 0
fi

if [[ ! -f backend/go.mod || ! -f backend/cmd/server/main.go ]]; then
  echo "[seed] 后端尚未实现（缺少 backend/go.mod 或 backend/cmd/server/main.go）。" >&2
  echo "        先运行 --check 校验种子；实现完成后本脚本通过 go run ./cmd/server --seed-only 幂等灌种。" >&2
  exit 1
fi

echo "[seed] 通过 go run ./cmd/server --seed-only 幂等灌种（需 MOMA_DB_DSN；空库才写入）"
cd backend
GOFLAGS=-buildvcs=false MOMA_SEED_ONLY=1 go run ./cmd/server --seed-only
