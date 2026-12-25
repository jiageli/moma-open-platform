#!/usr/bin/env bash
# MoMA 健康检查：产品前端 /moma/、后端 /moma/api/v1/health、AI /health；非 200 或字段异常退出非零。
set -Eeuo pipefail

APP_URL="${MOMA_APP_URL:-http://127.0.0.1:30007}"
API_URL="${MOMA_API_URL:-$APP_URL/moma/api/v1}"
AI_URL="${MOMA_AI_URL:-http://127.0.0.1:18151}"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

fail() { echo "[health] FAIL: $*" >&2; exit 1; }

log() { echo "[health] $*"; }

code="$(curl -sS --max-time 10 -o "$TMP/index.html" -w '%{http_code}' "$APP_URL/moma/" || echo 000)"
[[ "$code" == "200" ]] || fail "前端 $APP_URL/moma/ 返回 $code"
grep -qi "MoMA" "$TMP/index.html" || fail "前端页面未见 MoMA 标识"

code="$(curl -sS --max-time 10 -o "$TMP/health.json" -w '%{http_code}' "$API_URL/health" || echo 000)"
[[ "$code" == "200" ]] || fail "后端 $API_URL/health 返回 $code"
python3 - "$TMP/health.json" <<'PY'
import json, sys
d = json.load(open(sys.argv[1]))
data = d.get("data", d)
assert data.get("status") == "ok", f"后端 health status 非 ok: {data.get('status')}"
assert data.get("db") == "ok", f"后端 db 非 ok: {data.get('db')}"
assert data.get("ai") in ("ok", "degraded"), f"后端 ai 状态异常: {data.get('ai')}"
assert "boundary" in d, "health 缺少 boundary"
print("[health] 后端 health ok（db=ok, ai=%s）" % data.get("ai"))
PY

code="$(curl -sS --max-time 10 -o "$TMP/ai.json" -w '%{http_code}' "$AI_URL/health" || echo 000)"
[[ "$code" == "200" ]] || fail "AI $AI_URL/health 返回 $code"
python3 - "$TMP/ai.json" <<'PY'
import json, sys
d = json.load(open(sys.argv[1]))
assert str(d.get("status", "")).lower() in ("ok", "degraded"), f"AI health 异常: {d.get('status')}"
print("[health] AI health 可达（%s）" % d.get("status"))
PY

log "PASS: 前端/后端/AI 健康检查通过（$APP_URL/moma/）"
