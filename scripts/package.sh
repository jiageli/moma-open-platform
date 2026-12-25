#!/usr/bin/env bash
# MoMA 打包：校验契约，构建前端/后端产物，产出不含证据/密钥/依赖的源码与构建包。
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

fail() { echo "[package] FAIL: $*" >&2; exit 1; }

python3 scripts/contract.py check
bash scripts/seed-demo.sh --check

[[ -f frontend/package.json ]] || fail "缺少 frontend/package.json"
if [[ ! -d frontend/node_modules ]]; then
  (cd frontend && npm ci --no-audit --no-fund --registry=https://registry.npmmirror.com)
fi
(cd frontend && npm run build)

[[ -f backend/go.mod ]] || fail "缺少 backend/go.mod"
mkdir -p build
(cd backend && GOFLAGS=-buildvcs=false go build -o "$ROOT/build/moma-server" ./cmd/server)

mkdir -p dist
OUT="$ROOT/dist/moma-open-platform-v1.tar.gz"
tar -czf "$OUT" \
  --exclude='./.git' --exclude='./evidence' --exclude='./test-report' \
  --exclude='./frontend/node_modules' --exclude='./ai/.venv' --exclude='./dist' \
  --exclude='./logs' --exclude='./deploy/.env' --exclude='./.env' \
  --exclude='*.db' --exclude='*.log' --exclude='*.tar.gz' \
  -C "$ROOT" .

# 校验包内关键内容与禁止项
tar -tzf "$OUT" | grep -q '^\./requirement.md$' || fail "包内缺少 requirement.md"
tar -tzf "$OUT" | grep -q '^\./openapi.yaml$' || fail "包内缺少 openapi.yaml"
tar -tzf "$OUT" | grep -q '^\./frontend/dist/index.html$' || fail "包内缺少 frontend/dist/index.html"
tar -tzf "$OUT" | grep -q '^\./build/moma-server$' || fail "包内缺少 build/moma-server"
if tar -tzf "$OUT" | grep -Eq '(^\./evidence/|^\./test-report/|deploy/\.env$|\.git/)'; then
  fail "包内含证据/真实 env/.git（禁止）"
fi

echo "[package] PASS: $OUT ($(du -h "$OUT" | cut -f1))"
