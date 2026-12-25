#!/usr/bin/env bash
# MoMA 生产部署（30007 /moma/）：compose config -> up --build -> 幂等灌种 -> healthcheck。
# 不打印/不写入密钥；deploy/.env 由部署环境提供（示例见 deploy/.env.example）。
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

fail() { echo "[deploy] FAIL: $*" >&2; exit 1; }

[[ -f deploy/docker-compose.yml ]] || fail "缺少 deploy/docker-compose.yml"
[[ -f deploy/.env ]] || fail "缺少 deploy/.env（从 deploy/.env.example 复制并由部署环境注入真实值；不得提交仓库）"
command -v docker >/dev/null 2>&1 || fail "缺少 docker"

docker compose -f deploy/docker-compose.yml config >/dev/null
bash scripts/seed-demo.sh --check

docker compose -f deploy/docker-compose.yml up -d --build

for _ in $(seq 1 90); do
  if curl -fsS --max-time 2 "http://127.0.0.1:30007/moma/api/v1/health" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

# 空库幂等灌种（后端镜像固定路径 /app/moma-backend；已存在数据则跳过）
docker compose -f deploy/docker-compose.yml exec -T backend sh -lc 'MOMA_SEED_ONLY=1 /app/moma-backend --seed-only'

MOMA_APP_URL="${MOMA_APP_URL:-http://127.0.0.1:30007}" bash scripts/healthcheck.sh
echo "[deploy] PASS: 30007 /moma/ 已部署并通过健康检查"
