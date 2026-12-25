#!/usr/bin/env bash
# MoMA 发布：确认后构建并打包；如 MOMA_PUBLISH_TO_DEPLOY=1 则触发 deploy-server.sh。
# 不自动 git push、不提交证据、不吞错。
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

fail() { echo "[publish] FAIL: $*" >&2; exit 1; }

if [[ "${1:-}" == "--dry-run" ]]; then
  echo "[publish] dry-run: 仅校验与打包"
else
  [[ "${MOMA_PUBLISH_CONFIRM:-}" == "1" ]] || fail "未确认发布。设置 MOMA_PUBLISH_CONFIRM=1 后重试；不自动 push/部署。"
fi

python3 scripts/contract.py check
bash scripts/seed-demo.sh --check
bash scripts/package.sh

if [[ "${MOMA_PUBLISH_TO_DEPLOY:-}" == "1" && "${1:-}" != "--dry-run" ]]; then
  bash scripts/deploy-server.sh
fi

echo "[publish] PASS: 发布包已生成 dist/moma-open-platform-v1.tar.gz"
