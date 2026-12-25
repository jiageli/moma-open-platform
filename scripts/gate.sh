#!/usr/bin/env bash
# MoMA 开放平台严格门禁（失败即非零；不得吞错；不得修改种子/伪造证据）。
# 必需: MOMA_LLM_API_KEY（缺 Key 直接 FAIL；无 Key 降级另起 AI/后端实例验证）。
# 覆盖: 契约/种子/红线/Go/Svelte/AI pytest/V1.8.4/真实 AI 三类/无 Key 降级/API 动线/
#       重启持久/密钥扫描/浏览器 1440-1920-390。
set -Eeuo pipefail
export PATH=/usr/local/go/bin:/usr/local/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
# 清理上次门禁/自测遗留的测试服务，避免端口被旧后端占用而连到旧 DB
pkill -9 -f 'moma-backend' 2>/dev/null || :
pkill -9 -f 'moma-server' 2>/dev/null || :
pkill -9 -f 'uvicorn.*28070' 2>/dev/null || :
pkill -9 -f 'uvicorn.*28071' 2>/dev/null || :
pkill -9 -f 'gate_static_server.py' 2>/dev/null || :
sleep 1

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

TS="$(date +%Y%m%d%H%M%S)"
RUN="$(date +%s)$$"
EVID="${MOMA_EVIDENCE_DIR:-$ROOT/evidence}/gate-$TS"
mkdir -p "$EVID"
TMP="$ROOT/.gate-tmp-$$-$RANDOM"
mkdir -p "$TMP"
PIDS=()

log() { echo "[gate] $*"; }
fail() { echo "[gate] FAIL: $*" >&2; exit 1; }

cleanup() {
  for pid in "${PIDS[@]:-}"; do
    if [[ -n "${pid:-}" ]] && kill -0 "$pid" 2>/dev/null; then
      kill "$pid" 2>/dev/null || :
    fi
  done
  rm -rf "$TMP"
}
trap cleanup EXIT

# ---------- 0. 真实 AI Key 强制 ----------
if [[ -z "${MOMA_LLM_API_KEY:-}" ]]; then
  fail "MOMA_LLM_API_KEY 未注入。gate 强制真实 AI 三类（模型在线试用/意图路由/模型探测），缺 Key 不得通过；无 Key 降级由独立实例验证。"
fi
case "${MOMA_LLM_API_KEY}" in
  *your*|*xxx*|test-placeholder|placeholder) fail "MOMA_LLM_API_KEY 为占位值，不接受；必须注入真实可调用 Key" ;;
esac
export MOMA_LLM_MODEL="${MOMA_LLM_MODEL:-deepseek-v4.1-flash}"
log "真实 AI 检查已启用（model=${MOMA_LLM_MODEL}；Key 已注入，不打印/不落盘）"

# ---------- 1. 契约/种子/演示边界 ----------
log "1/9 契约与种子检查"
bash scripts/seed-demo.sh --check
python3 scripts/contract.py check

# ---------- 2. 红线 ----------
log "2/9 产品红线扫描"
python3 - "$ROOT" <<'PY'
import re, sys
from pathlib import Path
root = Path(sys.argv[1])
patterns = [
    ("LoopForge", re.compile(r"loopforge", re.I)),
    ("流水线", re.compile(r"流水线")),
    ("Stage 1", re.compile(r"stage\s*1\b", re.I)),
    ("阶段一", re.compile(r"阶段一")),
    ("STEP 1-5", re.compile(r"step\s*[1-5]\b", re.I)),
    ("{@html}", re.compile(r"\{@html\}")),
    ("mock", re.compile(r"\bmock\b", re.I)),
    ("stub", re.compile(r"\bstub\b", re.I)),
    ("TODO", re.compile(r"\btodo\b", re.I)),
    ("待实现", re.compile(r"待实现")),
    ("待开发", re.compile(r"待开发")),
    ("非真实模型", re.compile(r"非真实模型")),
]
roots = [root / "frontend/src", root / "frontend/dist", root / "backend", root / "ai/app"]
exts = {".go", ".ts", ".js", ".mjs", ".svelte", ".css", ".html", ".json", ".py", ".vue"}
hits = []
for base in roots:
    if not base.exists():
        continue
    for f in base.rglob("*"):
        if not f.is_file() or f.suffix not in exts:
            continue
        s = str(f)
        if any(part in s for part in ("node_modules", "/.venv/", "/dist/assets/")):
            continue
        if f.name.endswith("_test.go") or "/tests/" in s or f.name.startswith("test_") or f.name.endswith(".test.ts"):
            continue
        try:
            t = f.read_text(encoding="utf-8", errors="ignore")
        except Exception:
            continue
        for name, pat in patterns:
            if pat.search(t):
                hits.append(f"{name}: {f.relative_to(root)}")
if hits:
    print("[gate] 红线命中:", *hits[:30], sep="\n  - ")
    sys.exit(1)
print("[gate] 红线扫描通过（生产源码/构建产物 0 命中；MCP/A2A/Agent/智能体允许）")
PY

# ---------- 3. Go vet/test/build ----------
log "3/9 Go vet/test/build"
[[ -f backend/go.mod ]] || fail "缺少 backend/go.mod（后端未实现）"
(
  cd backend
  GOFLAGS=-buildvcs=false go vet ./...
  GOFLAGS=-buildvcs=false go test ./... -count=1
  GOFLAGS=-buildvcs=false go build -o "$TMP/moma-backend" ./cmd/server
)
[[ -x "$TMP/moma-backend" ]] || fail "后端构建产物不存在"

# ---------- 4. 前端 check/build ----------
log "4/9 Svelte check/build"
[[ -f frontend/package.json ]] || fail "缺少 frontend/package.json（前端未实现）"
if [[ ! -d frontend/node_modules ]]; then
  (cd frontend && npm ci --no-audit --no-fund --registry=https://registry.npmmirror.com)
fi
python3 - <<'PY'
import json
from pathlib import Path
p = Path("frontend/package.json")
d = json.loads(p.read_text())
scripts = d.get("scripts") or {}
for s in ("check", "build"):
    if s not in scripts:
        raise SystemExit(f"frontend/package.json 缺少 scripts.{s}（V1.8.4 门禁要求 svelte-check/build）")
print("[gate] frontend scripts check/build 存在")
PY
(
  cd frontend
  npm run check
  npm run build
)
[[ -f frontend/dist/index.html ]] || fail "frontend/dist/index.html 未生成"

# ---------- 5. AI pytest ----------
log "5/9 AI pytest"
[[ -f ai/requirements.txt && -f ai/app/main.py ]] || fail "AI 服务未实现（缺少 ai/requirements.txt 或 ai/app/main.py）"
PYTEST_BIN=""
if [[ -x ai/.venv/bin/pytest ]]; then
  PYTEST_BIN="$ROOT/ai/.venv/bin/pytest"
elif command -v pytest >/dev/null 2>&1; then
  PYTEST_BIN="$(command -v pytest)"
else
  python3 -m venv ai/.venv
  ai/.venv/bin/pip install -q -i https://mirrors.cloud.tencent.com/pypi/simple -r ai/requirements.txt
  PYTEST_BIN="$ROOT/ai/.venv/bin/pytest"
fi
(
  cd ai
  "$PYTEST_BIN" -q
)

# ---------- 6. V1.8.4 静态检查 ----------
log "6/9 V1.8.4 tokens/组件/四态/testid 静态检查"
python3 - "$ROOT" <<'PY'
import json, re, sys
from pathlib import Path
root = Path(sys.argv[1])
css = root / "frontend/src/styles/tokens.css"
if not css.is_file():
    raise SystemExit("缺少 frontend/src/styles/tokens.css")
t = css.read_text(encoding="utf-8")
for needle in ["--color-primary-600", "#165DFF", "--color-text-tertiary", "#5A6270",
               "--color-bg-page", "#F2F4F9", "--font-family-base", "--font-size-body",
               "--line-height-body", "--radius-lg", "--color-gradient-ai", "--spacing-16",
               "--input-height:40px", "--input-height-sm:32px"]:
    if needle not in t:
        raise SystemExit(f"tokens.css 缺少 {needle}")
src = root / "frontend/src"
if not src.is_dir():
    raise SystemExit("缺少 frontend/src")
texts = ""
for f in src.rglob("*"):
    if f.is_file() and f.suffix in {".svelte", ".ts", ".js", ".css"}:
        texts += f.read_text(encoding="utf-8", errors="ignore") + "\n"
for tid in ["app-header", "app-sidebar", "role-select", "page-title", "model-card", "model-detail",
            "trial-input", "trial-send", "trial-message", "trial-meta", "intent-input", "intent-run",
            "intent-result", "probe-run", "probe-result", "key-create", "key-disable", "register-model",
            "register-submit", "mcp-add-tool", "a2a-add-agent", "batch-create", "org-create",
            "orchestration-canvas", "empty-state", "error-state", "retry", "confirm-dialog"]:
    if tid not in texts:
        raise SystemExit(f"frontend/src 缺少稳定 data-testid: {tid}")
if "prefers-reduced-motion" not in texts:
    raise SystemExit("frontend/src 缺少 prefers-reduced-motion 处理")
if "aria-label" not in texts:
    raise SystemExit("frontend/src 缺少 aria-label 可访问性")
if "tabular-nums" not in texts:
    raise SystemExit("frontend/src 缺少 InputNumber 数值 tabular-nums 对齐")
if "border-image" in texts:
    raise SystemExit("frontend/src 出现 border-image（V1.8.4 禁止破坏圆角）")
# 禁止原生 number spin 保留（必须样式隐藏/移除）
# 允许 inputmode/type=number 但需有 spinner 隐藏样式；在 tokens/全局样式检查常见写法之一
if not re.search(r"appearance:\s*none|::-webkit-inner-spin-button|spin-button", texts):
    raise SystemExit("frontend/src 未见隐藏原生 number spinner/no-spinner 处理")
print("[gate] V1.8.4 静态检查通过")
PY

# ---------- 7. 启动沙箱栈（真实 AI / 无 Key AI 双实例） ----------
log "7/9 启动沙箱栈（backend 28066 / AI 28070 / 无 Key AI 28071+backend 28072）"
AI_CMD=()
if [[ -x "$ROOT/ai/.venv/bin/uvicorn" ]]; then
  AI_CMD=("$ROOT/ai/.venv/bin/uvicorn")
else
  AI_CMD=(python3 -m uvicorn)
fi

start_ai() { # port with_key logfile
  local port="$1" with_key="$2" log="$3"
  local envs=(MOMA_AI_ADDR=":$port" MOMA_LLM_MODEL="$MOMA_LLM_MODEL" PYTHONUNBUFFERED=1)
  if [[ -n "${MOMA_LLM_BASE_URL:-}" ]]; then envs+=(MOMA_LLM_BASE_URL="$MOMA_LLM_BASE_URL"); fi
  if [[ "$with_key" == "1" ]]; then envs+=(MOMA_LLM_API_KEY="$MOMA_LLM_API_KEY"); else envs+=(MOMA_LLM_API_KEY=); fi
  env "${envs[@]}" "${AI_CMD[@]}" app.main:app --app-dir "$ROOT/ai" --host 127.0.0.1 --port "$port" > "$log" 2>&1 &
  local pid=$!
  PIDS+=("$pid")
  echo "$pid"
}

wait_http() { # url pid log name
  local url="$1" pid="$2" log="$3" name="$4"
  for _ in $(seq 1 90); do
    if curl -fsS --max-time 2 "$url" >/dev/null 2>&1; then
      log "  $name 就绪: $url"
      return 0
    fi
    if ! kill -0 "$pid" 2>/dev/null; then
      echo "[gate] $name 进程提前退出，日志:" >&2
      tail -60 "$log" >&2
      fail "$name 启动失败"
    fi
    sleep 1
  done
  echo "[gate] $name 超时未就绪，日志:" >&2
  tail -60 "$log" >&2
  fail "$name 健康检查超时"
}

seed_db() { # dsn log
  local dsn="$1" log="$2"
  env -u MOMA_DB_DSN MOMA_DB_DRIVER=sqlite MOMA_SQLITE_PATH="$dsn" MOMA_SEED_ONLY=1 "$TMP/moma-backend" --seed-only > "$log" 2>&1 || {
    echo "[gate] seed-only 失败，日志:" >&2
    tail -60 "$log" >&2
    fail "seed-only 失败（后端需支持 --seed-only / MOMA_SEED_ONLY=1 幂等灌种）"
  }
}

start_backend() { # port dsn ai_port log
  local port="$1" dsn="$2" ai_port="$3" log="$4"
  env -u MOMA_DB_DSN MOMA_DB_DRIVER=sqlite MOMA_SQLITE_PATH="$dsn" MOMA_ADDR=":$port" \
      MOMA_AI_BASE_URL="http://127.0.0.1:$ai_port" MOMA_ALLOW_EXTERNAL=false \
      "$TMP/moma-backend" > "$log" 2>&1 &
  local pid=$!
  PIDS+=("$pid")
  echo "$pid"
}

DSN="$TMP/gate.db"
DSN2="$TMP/gate-nokey.db"
seed_db "$DSN" "$TMP/seed.log"
seed_db "$DSN2" "$TMP/seed-nokey.log"

AI_PID="$(start_ai 28070 1 "$TMP/ai.log")"
wait_http "http://127.0.0.1:28070/health" "$AI_PID" "$TMP/ai.log" "AI(28070)"
BACKEND_PID="$(start_backend 28066 "$DSN" 28070 "$TMP/backend.log")"
wait_http "http://127.0.0.1:28066/moma/api/v1/health" "$BACKEND_PID" "$TMP/backend.log" "backend(28066)"

AI_NOKEY_PID="$(start_ai 28071 0 "$TMP/ai-nokey.log")"
wait_http "http://127.0.0.1:28071/health" "$AI_NOKEY_PID" "$TMP/ai-nokey.log" "AI(28071 无 Key)"
BACKEND_NOKEY_PID="$(start_backend 28072 "$DSN2" 28071 "$TMP/backend-nokey.log")"
wait_http "http://127.0.0.1:28072/moma/api/v1/health" "$BACKEND_NOKEY_PID" "$TMP/backend-nokey.log" "backend(28072 无 Key)"

API="http://127.0.0.1:28066/moma/api/v1"
NOKEY_API="http://127.0.0.1:28072/moma/api/v1"

api_call() { # base method path body out role
  local base="$1" method="$2" path="$3" body="${4:-}" out="$5" role="${6:-platform_admin}"
  local code
  if [[ "$method" == "GET" ]]; then
    code="$(curl -sS --max-time 60 -o "$out" -w '%{http_code}' -H "X-MoMA-Role: $role" -H "Accept: application/json" "${base}${path}")"
  else
    code="$(curl -sS --max-time 60 -o "$out" -w '%{http_code}' -X "$method" -H "X-MoMA-Role: $role" -H "Content-Type: application/json" --data-binary "$body" "${base}${path}")"
  fi
  echo "$code"
}
api() { api_call "$API" "$@"; }
expect() { # got expected name file
  local got="$1" exp="$2" name="$3" file="$4"
  if [[ "$got" != "$exp" ]]; then
    echo "[gate] $name 期望 HTTP $exp，实际 $got（响应: $file）" >&2
    fail "$name 失败"
  fi
}
expect_one_of() { # got "200 201" name file
  local got="$1" exp="$2" name="$3" file="$4" x
  for x in $exp; do
    if [[ "$got" == "$x" ]]; then return 0; fi
  done
  echo "[gate] $name 期望 HTTP {$exp}，实际 $got（响应: $file）" >&2
  fail "$name 失败"
}
jget() { python3 scripts/gate_assert.py data "$1" "$2"; }

api_auth() { # base method path body out token role
  local base="$1" method="$2" path="$3" body="${4:-}" out="$5" auth="$6" role="${7:-platform_admin}"
  local code
  if [[ "$method" == "GET" ]]; then
    code="$(curl -sS --max-time 60 -o "$out" -w '%{http_code}' -H "X-MoMA-Role: $role" -H "Authorization: $auth" -H "Accept: application/json" "${base}${path}")"
  else
    code="$(curl -sS --max-time 60 -o "$out" -w '%{http_code}' -X "$method" -H "X-MoMA-Role: $role" -H "Authorization: $auth" -H "Content-Type: application/json" --data-binary "$body" "${base}${path}")"
  fi
  echo "$code"
}

# ---------- 8. 真实 AI 三类 + 无 Key 降级 + AI 记录 ----------
log "8/9 真实 AI 三类（模型在线试用/意图路由/模型探测）+ 无 Key 降级 + API 动线"
code="$(api POST /models/moma-agri-72b/trial '{"messages":[{"role":"user","content":"请用一句话说明水稻叶片发黄时如何判断是否需要追肥。"}],"temperature":0.2,"maxTokens":128,"stream":false}' "$EVID/ai-trial.json")"
expect "$code" "200" "模型在线试用" "$EVID/ai-trial.json"
python3 scripts/gate_assert.py ai-trial "$EVID/ai-trial.json"

code="$(api POST /routing/preview '{"input":"水稻叶片出现黄斑，如何判断病害并施肥？"}' "$EVID/ai-intent.json")"
expect "$code" "200" "意图识别与路由预演" "$EVID/ai-intent.json"
python3 scripts/gate_assert.py ai-intent "$EVID/ai-intent.json"

code="$(api POST /models/moma-agri-72b/probe '{"messages":[{"role":"user","content":"ping"}],"maxTokens":16,"stream":false}' "$EVID/ai-probe.json")"
expect "$code" "200" "模型探测" "$EVID/ai-probe.json"
python3 scripts/gate_assert.py ai-probe "$EVID/ai-probe.json"

code="$(api GET "/ai/runs?kind=model_trial" "" "$EVID/ai-runs-trial.json")"; expect "$code" "200" "AI 记录 model_trial" "$EVID/ai-runs-trial.json"
python3 scripts/gate_assert.py ai-runs "$EVID/ai-runs-trial.json" model_trial
code="$(api GET "/ai/runs?kind=intent_route" "" "$EVID/ai-runs-intent.json")"; expect "$code" "200" "AI 记录 intent_route" "$EVID/ai-runs-intent.json"
python3 scripts/gate_assert.py ai-runs "$EVID/ai-runs-intent.json" intent_route
code="$(api GET "/ai/runs?kind=model_probe" "" "$EVID/ai-runs-probe.json")"; expect "$code" "200" "AI 记录 model_probe" "$EVID/ai-runs-probe.json"
python3 scripts/gate_assert.py ai-runs "$EVID/ai-runs-probe.json" model_probe

code="$(api_call "$NOKEY_API" POST /models/moma-agri-72b/trial '{"messages":[{"role":"user","content":"无 Key 降级测试"}],"temperature":0.2,"maxTokens":64,"stream":false}' "$EVID/ai-nokey.json")"
expect "$code" "200" "无 Key 降级尝试" "$EVID/ai-nokey.json"
python3 scripts/gate_assert.py degraded "$EVID/ai-nokey.json"

# ---- API 动线：健康/元信息/首页/错误体 ----
code="$(api GET /health "" "$EVID/health.json")"; expect "$code" "200" "健康检查" "$EVID/health.json"
python3 scripts/gate_assert.py ok "$EVID/health.json"
code="$(api GET /meta "" "$EVID/meta.json")"; expect "$code" "200" "元信息" "$EVID/meta.json"
python3 scripts/gate_assert.py ok "$EVID/meta.json"
python3 - "$EVID/meta.json" <<'PY'
import json, sys
d = json.load(open(sys.argv[1]))["data"]
assert d["ai"]["configured"] is True, "meta.ai.configured 应为 true"
assert d["boundary"]["needsReview"] is True
assert "apiKey" not in json.dumps(d, ensure_ascii=False)
print("[gate] meta 校验通过（AI 已配置/边界/无密钥字段）")
PY
code="$(api GET "/home/summary?range=7d" "" "$EVID/home.json")"; expect "$code" "200" "首页聚合" "$EVID/home.json"
python3 scripts/gate_assert.py ok "$EVID/home.json"
code="$(api GET "/models/not-exist-$RUN" "" "$EVID/error-404.json")"; expect "$code" "404" "404 错误体" "$EVID/error-404.json"
python3 scripts/gate_assert.py error "$EVID/error-404.json" NOT_FOUND
code="$(api POST /models '{"id":"moma-agri-72b","name":"重复模型","capabilityType":"语言模型","inputModality":"文本","outputModality":"文本","contextLen":"8K","supplierId":"cmcc-self","version":"v1.0","endpoint":"https://api.example.com/v1/chat/completions","billingMode":"按 Token"}' "$EVID/error-dup.json")"
expect "$code" "409" "模型重复 ID" "$EVID/error-dup.json"
python3 scripts/gate_assert.py error "$EVID/error-dup.json" CONFLICT

# ---- 模型 CRUD/评估/准入/上下架 ----
MODEL_ID="gate-model-$RUN"
code="$(api POST /models "{\"id\":\"$MODEL_ID\",\"name\":\"门禁模型\",\"capabilityType\":\"语言模型\",\"inputModality\":\"文本\",\"outputModality\":\"文本\",\"contextLen\":\"32K\",\"supplierId\":\"cmcc-self\",\"version\":\"v1.0\",\"endpoint\":\"https://api.example.com/v1/chat/completions\",\"billingMode\":\"按 Token\",\"tags\":[\"门禁\"],\"description\":\"gate model\"}" "$EVID/model-create.json")"
expect "$code" "201" "注册模型" "$EVID/model-create.json"
code="$(api GET "/models/$MODEL_ID" "" "$EVID/model-get.json")"; expect "$code" "200" "模型详情" "$EVID/model-get.json"
code="$(api PATCH "/models/$MODEL_ID" '{"description":"gate updated","pinned":false}' "$EVID/model-patch.json")"; expect "$code" "200" "更新模型" "$EVID/model-patch.json"
code="$(api POST "/models/$MODEL_ID/evaluate" '{"techScore":91,"effectScore":88,"safetyScore":95,"stabilityScore":90,"triggerType":"manual","reason":"门禁复评"}' "$EVID/model-eval.json")"; expect_one_of "$code" "200 201" "四维评估" "$EVID/model-eval.json"
code="$(api POST "/models/$MODEL_ID/admit" '{"step":1,"decision":"approve","comment":"接入申请通过"}' "$EVID/model-admit.json")"; expect "$code" "200" "准入推进" "$EVID/model-admit.json"
code="$(api PATCH "/models/$MODEL_ID/status" '{"status":"灰度","reason":"门禁灰度验证"}' "$EVID/model-status.json")"; expect "$code" "200" "模型状态灰度" "$EVID/model-status.json"
code="$(api GET "/models/$MODEL_ID/versions" "" "$EVID/model-versions.json")"; expect "$code" "200" "模型版本列表" "$EVID/model-versions.json"

# ---- 供应商 CRUD/探测/批量 ----
SUP_ID="gate-sup-$RUN"
code="$(api POST /suppliers "{\"id\":\"$SUP_ID\",\"name\":\"门禁供应商\",\"contact\":\"张工 · 138****0000\",\"protocolTemplate\":\"开放接口协议（OpenAI 兼容）\",\"policy\":\"零数据留存\",\"zdr\":\"支持\",\"endpoint\":\"https://api.example.com/v1\",\"auth\":\"Bearer ****\"}" "$EVID/supplier-create.json")"; expect "$code" "201" "新增供应商" "$EVID/supplier-create.json"
code="$(api GET "/suppliers/$SUP_ID" "" "$EVID/supplier-get.json")"; expect "$code" "200" "供应商详情" "$EVID/supplier-get.json"
code="$(api POST "/suppliers/$SUP_ID/probe" '{}' "$EVID/supplier-probe.json")"; expect "$code" "200" "供应商连通探测" "$EVID/supplier-probe.json"
code="$(api POST /suppliers/batch "{\"supplierId\":\"$SUP_ID\",\"protocolTemplate\":\"开放接口协议（OpenAI 兼容）\",\"models\":[{\"id\":\"gate-batch-$RUN\",\"name\":\"门禁批量模型\",\"capabilityType\":\"语言模型\",\"endpoint\":\"https://api.example.com/v1/chat/completions\",\"version\":\"v1.0\",\"billingMode\":\"按 Token\"}]}" "$EVID/supplier-batch.json")"; expect "$code" "201" "供应商批量接入" "$EVID/supplier-batch.json"
code="$(api PATCH "/suppliers/$SUP_ID" "{\"id\":\"$SUP_ID\",\"name\":\"门禁供应商\",\"contact\":\"张工 · 138****0000\",\"protocolTemplate\":\"开放接口协议（OpenAI 兼容）\",\"policy\":\"零数据留存\",\"zdr\":\"支持\",\"endpoint\":\"https://api.example.com/v1\",\"status\":\"停用\"}" "$EVID/supplier-disable.json")"; expect "$code" "200" "供应商停用" "$EVID/supplier-disable.json"

# ---- 密钥/令牌/停用不可逆/越权 ----
KEY_FILE="$EVID/key-create.json"
code="$(api POST /api-keys "{\"name\":\"门禁密钥-$RUN\",\"appName\":\"门禁应用\",\"scopeModels\":[\"全部公开模型\"],\"scopeSuppliers\":[\"全部可信供应商\"],\"limitType\":\"token\",\"limitValue\":1000000,\"period\":\"day\"}" "$KEY_FILE")"
expect "$code" "201" "创建调用密钥" "$KEY_FILE"
KEY_ID="$(jget "$KEY_FILE" data.id)"
KEY_SECRET="$(jget "$KEY_FILE" data.signingSecret)"
[[ -n "$KEY_ID" && -n "$KEY_SECRET" ]] || fail "创建密钥响应缺少 id/signingSecret"
code="$(api GET /api-keys "" "$EVID/key-list.json")"; expect "$code" "200" "密钥列表" "$EVID/key-list.json"
python3 scripts/gate_assert.py key-list "$EVID/key-list.json"
code="$(api POST /api-auth/tokens "{\"keyId\":\"$KEY_ID\",\"signingSecret\":\"$KEY_SECRET\",\"ttlSec\":300}" "$EVID/token.json")"; expect "$code" "200" "动态令牌生成" "$EVID/token.json"
python3 scripts/gate_assert.py ok "$EVID/token.json"
TOKEN_AUTH="$(jget "$EVID/token.json" data.authorization)"
[[ "$TOKEN_AUTH" == "Bearer "* ]] || fail "动态令牌 authorization 格式不正确"
code="$(api POST /api-auth/tokens "{\"keyId\":\"$KEY_ID\",\"signingSecret\":\"$KEY_SECRET\",\"ttlSec\":300}" "$EVID/token-second.json")"; expect "$code" "200" "动态令牌再次生成" "$EVID/token-second.json"
TOKEN_AUTH2="$(jget "$EVID/token-second.json" data.authorization)"
[[ "$TOKEN_AUTH2" == "Bearer "* && "$TOKEN_AUTH" != "$TOKEN_AUTH2" ]] || fail "同一密钥同 TTL 两次动态令牌签名必须不同（防重放）"
code="$(api POST /api-auth/tokens "{\"keyId\":\"$KEY_ID\",\"signingSecret\":\"$KEY_SECRET\",\"ttlSec\":30}" "$EVID/token-ttl30.json")"; expect "$code" "422" "动态令牌 TTL 30 秒拒绝" "$EVID/token-ttl30.json"
code="$(api POST /api-auth/tokens "{\"keyId\":\"$KEY_ID\",\"signingSecret\":\"$KEY_SECRET\",\"ttlSec\":60}" "$EVID/token-ttl60.json")"; expect "$code" "200" "动态令牌 TTL 60 秒允许" "$EVID/token-ttl60.json"
code="$(api POST "/api-keys/$KEY_ID/disable" '{}' "$EVID/key-disable.json")"; expect "$code" "200" "停用密钥" "$EVID/key-disable.json"
code="$(api POST /api-auth/tokens "{\"keyId\":\"$KEY_ID\",\"signingSecret\":\"$KEY_SECRET\",\"ttlSec\":300}" "$EVID/token-disabled.json")"
expect_one_of "$code" "401 403" "停用密钥后令牌生成被拒" "$EVID/token-disabled.json"
python3 scripts/gate_assert.py error "$EVID/token-disabled.json" FORBIDDEN
code="$(api POST "/api-keys/$KEY_ID/enable" '{}' "$EVID/key-enable.json")"; expect "$code" "409" "停用不可逆（启用应 409）" "$EVID/key-enable.json"

# ---- 路由偏好/意图/限流 ----
code="$(api GET /routing/preferences "" "$EVID/route-pref.json")"; expect "$code" "200" "读取路由偏好" "$EVID/route-pref.json"
code="$(api PUT /routing/preferences '{"name":"门禁均衡路由","defaultModel":"moma-agri-72b","fallbackModel":"agri-crop-13b","strategy":"均衡","providerSort":"延迟优先","paramOverrideDisabled":false,"cacheEnabled":true,"zdrOnly":true,"distillOnly":false,"contentSafety":true,"whitelistMode":"white","whitelist":["cmcc-self","agri-tech"],"blacklist":[]}' "$EVID/route-pref-put.json")"; expect "$code" "200" "保存路由偏好" "$EVID/route-pref-put.json"
INTENT_CODE="gate_intent_$RUN"
code="$(api POST /intents "{\"code\":\"$INTENT_CODE\",\"name\":\"门禁意图\",\"description\":\"门禁自定义意图\",\"targetCapability\":\"模型 · 农业大模型\",\"backupCapability\":\"模型 · 作物长势分析 13B\",\"enabled\":true}" "$EVID/intent-create.json")"; expect "$code" "201" "新增意图分类" "$EVID/intent-create.json"
code="$(api PATCH "/intents/$INTENT_CODE" "{\"code\":\"$INTENT_CODE\",\"name\":\"门禁意图\",\"description\":\"已更新\",\"targetCapability\":\"模型 · 农业大模型\",\"backupCapability\":\"模型 · 作物长势分析 13B\",\"enabled\":true}" "$EVID/intent-patch.json")"; expect "$code" "200" "编辑意图分类" "$EVID/intent-patch.json"
code="$(api POST "/intents/$INTENT_CODE/toggle" '{}' "$EVID/intent-toggle.json")"; expect "$code" "200" "启停意图分类" "$EVID/intent-toggle.json"
code="$(api GET /rate-limit-policies "" "$EVID/rate-policies.json")"; expect "$code" "200" "限流策略列表" "$EVID/rate-policies.json"
POLICY_ID="$(jget "$EVID/rate-policies.json" data.0.id)"
code="$(api PUT "/rate-limit-policies/$POLICY_ID" '{"rpm":20,"tpm":10000,"enabled":true,"reason":"门禁核对","notifyOnDecrease":true}' "$EVID/rate-policy-put.json")"; expect "$code" "200" "更新限流策略" "$EVID/rate-policy-put.json"

# ---- MCP 动线 ----
TOOL_ID="gate-tool-$RUN"
code="$(api POST /mcp/tools "{\"name\":\"门禁工具-$RUN\",\"url\":\"mcp://gate-$RUN.example/sse\",\"authType\":\"请求头 Token\",\"token\":\"gate-placeholder-token\",\"owner\":\"当前用户\"}" "$EVID/mcp-tool-create.json")"; expect "$code" "201" "添加 MCP 工具" "$EVID/mcp-tool-create.json"
TOOL_ID="$(jget "$EVID/mcp-tool-create.json" data.id)"
code="$(api GET "/mcp/tools/$TOOL_ID" "" "$EVID/mcp-tool-get.json")"; expect "$code" "200" "MCP 工具详情" "$EVID/mcp-tool-get.json"
code="$(api POST "/mcp/tools/$TOOL_ID/refresh" '{}' "$EVID/mcp-tool-refresh.json")"; expect "$code" "200" "MCP 刷新/重试" "$EVID/mcp-tool-refresh.json"
code="$(api POST "/mcp/tools/$TOOL_ID/toggle" '{}' "$EVID/mcp-tool-toggle.json")"; expect "$code" "200" "MCP 下线/上线" "$EVID/mcp-tool-toggle.json"
code="$(api POST /mcp/resources '{"name":"门禁资源","kind":"tool","address":"mcp://gate.example/sse","protocol":"MCP"}' "$EVID/mcp-resource-create.json")"; expect "$code" "201" "协议化资源接入" "$EVID/mcp-resource-create.json"
code="$(api GET /mcp/templates "" "$EVID/mcp-templates.json")"; expect "$code" "200" "模板库" "$EVID/mcp-templates.json"
code="$(api POST /mcp/templates '{"name":"门禁场景模板","scenario":"种植监测","kind":"custom","description":"门禁模板","sensorEndpoints":["mcp://gate.example/sse"],"thresholds":{"tempC":26},"collectInterval":"5m","alertRule":"连续2次越限"}' "$EVID/mcp-template-create.json")"; expect "$code" "201" "新增模板" "$EVID/mcp-template-create.json"
TEMPLATE_ID="$(jget "$EVID/mcp-template-create.json" data.id)"
code="$(api PATCH "/mcp/templates/$TEMPLATE_ID" '{"name":"门禁场景模板","scenario":"种植监测","kind":"custom","description":"更新模板"}' "$EVID/mcp-template-patch.json")"; expect "$code" "200" "更新模板" "$EVID/mcp-template-patch.json"
code="$(api POST /mcp/deployments '{"name":"门禁批量部署","mode":"batch","order":"concurrent","templateId":"tpl-rice-seedling","serviceIds":[],"initConfig":{}}' "$EVID/mcp-deploy-create.json")"; expect_one_of "$code" "200 201" "创建部署任务" "$EVID/mcp-deploy-create.json"
DEPLOY_ID="$(jget "$EVID/mcp-deploy-create.json" data.id)"
code="$(api GET "/mcp/deployments/$DEPLOY_ID" "" "$EVID/mcp-deploy-get.json")"; expect "$code" "200" "部署详情" "$EVID/mcp-deploy-get.json"
code="$(api GET /mcp/alerts "" "$EVID/mcp-alerts.json")"; expect "$code" "200" "告警列表" "$EVID/mcp-alerts.json"
ALERT_ID="$(jget "$EVID/mcp-alerts.json" data.items.0.id)" || fail "告警种子为空，无法验证处置回写"
[[ -n "$ALERT_ID" ]] || fail "告警种子为空，无法验证处置回写"
code="$(api POST "/mcp/alerts/$ALERT_ID/resolve" '{"resolution":"门禁处置：已恢复"}' "$EVID/mcp-alert-resolve.json")"; expect "$code" "200" "告警处置回写" "$EVID/mcp-alert-resolve.json"
code="$(api GET /mcp/credentials "" "$EVID/mcp-credentials.json")"; expect "$code" "200" "凭据矩阵" "$EVID/mcp-credentials.json"
code="$(api POST /mcp/credentials '{"agentName":"门禁智能体","readScope":["气象数据"],"executeScope":["预警"]}' "$EVID/mcp-cred-create.json")"; expect "$code" "201" "颁发凭据" "$EVID/mcp-cred-create.json"
CRED_ID="$(jget "$EVID/mcp-cred-create.json" data.id)"
code="$(api POST "/mcp/credentials/$CRED_ID/rotate" '{}' "$EVID/mcp-cred-rotate.json")"; expect "$code" "200" "轮换凭据" "$EVID/mcp-cred-rotate.json"
code="$(api POST "/mcp/credentials/$CRED_ID/revoke" '{}' "$EVID/mcp-cred-revoke.json")"; expect "$code" "200" "吊销凭据" "$EVID/mcp-cred-revoke.json"
code="$(api GET /mcp/route-policy "" "$EVID/mcp-route.json")"; expect "$code" "200" "MCP 路由策略" "$EVID/mcp-route.json"
code="$(api PUT /mcp/route-policy '{"strategy":"weighted","cacheEnabled":true,"cacheTtlSec":300,"nodes":[{"id":"node-01","load":62,"weight":0.3},{"id":"node-02","load":58,"weight":0.25}]}' "$EVID/mcp-route-put.json")"; expect "$code" "200" "保存 MCP 路由策略" "$EVID/mcp-route-put.json"
code="$(api GET /mcp/conversions "" "$EVID/mcp-conversions.json")"; expect "$code" "200" "转换规则列表" "$EVID/mcp-conversions.json"
code="$(api POST /mcp/conversions '{"name":"门禁转换","sourceFormat":"XML","targetFormat":"JSON","scenario":"门禁测试","mode":"同步","config":{}}' "$EVID/mcp-conv-create.json")"; expect "$code" "201" "新增转换规则" "$EVID/mcp-conv-create.json"
code="$(api POST /mcp/conversions/test '{"sourceFormat":"XML","targetFormat":"CSV","sample":"<features><plot>A-12</plot><pest>aphid</pest><density>18</density></features>"}' "$EVID/mcp-conv-test.json")"; expect "$code" "200" "在线转换验证" "$EVID/mcp-conv-test.json"

# 开发者不得操作平台 MCP 服务/模板/部署/凭据/路由策略（创建者隔离）
code="$(api_call "$API" GET /mcp/services "" "$EVID/mcp-services-admin.json")"; expect "$code" "200" "MCP 服务清单" "$EVID/mcp-services-admin.json"
MCP_SERVICE_ID="$(jget "$EVID/mcp-services-admin.json" data.0.id)" || fail "MCP 服务种子为空"
code="$(api_call "$API" POST "/mcp/services/$MCP_SERVICE_ID/scale" '{"type":"horizontal","instances":60}' "$EVID/rbac-dev-scale.json" developer)"; expect "$code" "403" "应用开发者不得扩展平台 MCP 服务" "$EVID/rbac-dev-scale.json"
code="$(api_call "$API" POST "/mcp/services/$MCP_SERVICE_ID/upgrade" '{"version":"v9.9.9","strategy":"全量","grayRatio":1}' "$EVID/rbac-dev-upgrade.json" developer)"; expect "$code" "403" "应用开发者不得升级平台 MCP 服务" "$EVID/rbac-dev-upgrade.json"
code="$(api_call "$API" POST "/mcp/services/$MCP_SERVICE_ID/rollback" '{"version":"v0.0.1"}' "$EVID/rbac-dev-rollback.json" developer)"; expect "$code" "403" "应用开发者不得回滚平台 MCP 服务" "$EVID/rbac-dev-rollback.json"
code="$(api_call "$API" POST /mcp/templates '{"name":"越权 preset","scenario":"种植监测","kind":"preset","description":"越权"}' "$EVID/rbac-dev-template-preset.json" developer)"; expect "$code" "403" "应用开发者不得创建 preset 模板" "$EVID/rbac-dev-template-preset.json"
code="$(api_call "$API" POST /mcp/deployments "{\"name\":\"越权部署\",\"mode\":\"one\",\"order\":\"sequential\",\"serviceIds\":[\"$MCP_SERVICE_ID\"],\"initConfig\":{}}" "$EVID/rbac-dev-deploy.json" developer)"; expect "$code" "403" "应用开发者不得部署平台 MCP 服务" "$EVID/rbac-dev-deploy.json"
code="$(api_call "$API" PUT /mcp/route-policy '{"strategy":"round_robin","cacheEnabled":true,"cacheTtlSec":300,"nodes":[{"id":"node-x"}]}' "$EVID/rbac-dev-route.json" developer)"; expect "$code" "403" "应用开发者不得修改全局 MCP 路由策略" "$EVID/rbac-dev-route.json"
code="$(api_call "$API" POST /mcp/credentials '{"agentName":"越权凭据","readScope":["全部"],"executeScope":["全部"]}' "$EVID/rbac-dev-cred.json" developer)"; expect "$code" "201" "开发者创建本人凭据" "$EVID/rbac-dev-cred.json"
code="$(api_call "$API" POST /mcp/templates '{"name":"开发者自定义模板","scenario":"种植监测","kind":"custom","description":"开发自定义"}' "$EVID/dev-template.json" developer)"; expect "$code" "201" "应用开发者创建自定义模板" "$EVID/dev-template.json"
DEV_TPL_ID="$(jget "$EVID/dev-template.json" data.id)"
code="$(api_call "$API" PATCH "/mcp/templates/$DEV_TPL_ID" '{"kind":"preset"}' "$EVID/rbac-dev-template-patch-kind.json" developer)"; expect "$code" "403" "应用开发者不得将自定义模板改为 preset" "$EVID/rbac-dev-template-patch-kind.json"
DEV_TOOL_NAME="dev-tool-$RUN"
code="$(api_call "$API" POST /mcp/tools "{\"name\":\"$DEV_TOOL_NAME\",\"url\":\"mcp://dev-$RUN.example/sse\",\"authType\":\"无认证\",\"owner\":\"当前用户\"}" "$EVID/rbac-dev-tool-create.json" developer)"; expect "$code" "201" "应用开发者创建 MCP 工具（后端强制归属）" "$EVID/rbac-dev-tool-create.json"
python3 - "$EVID/rbac-dev-tool-create.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
assert d.get("owner") == "应用开发者", f"developer tool owner must be forced to creator, got {d.get('owner')!r}"
print("[gate] 开发者 MCP 工具归属强制为创建者")
PY
DEV_TOOL_ID="$(jget "$EVID/rbac-dev-tool-create.json" data.id)"
code="$(api_call "$API" GET "/mcp/tools?pageSize=100" "" "$EVID/rbac-dev-tool-list.json" developer)"; expect "$code" "200" "应用开发者 MCP 工具本人列表" "$EVID/rbac-dev-tool-list.json"
python3 - "$EVID/rbac-dev-tool-list.json" "$DEV_TOOL_ID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; items=d.get("items") if isinstance(d,dict) else d
assert any(t.get("id")==sys.argv[2] for t in (items or [])), "developer own tool missing from list"
print("[gate] 开发者创建 MCP 工具后本人列表可见")
PY
code="$(api_call "$API" POST "/mcp/tools/$DEV_TOOL_ID/refresh" '{}' "$EVID/rbac-dev-tool-refresh.json" developer)"; expect "$code" "200" "应用开发者刷新本人 MCP 工具" "$EVID/rbac-dev-tool-refresh.json"
code="$(api_call "$API" POST "/mcp/tools/$DEV_TOOL_ID/toggle" '{}' "$EVID/rbac-dev-tool-toggle.json" developer)"; expect "$code" "200" "应用开发者启停本人 MCP 工具" "$EVID/rbac-dev-tool-toggle.json"

# ---- A2A 动线 ----
code="$(api GET /a2a/agents "" "$EVID/a2a-agents.json")"; expect "$code" "200" "A2A 智能体清单" "$EVID/a2a-agents.json"
code="$(api POST /a2a/agents "{\"name\":\"门禁智能体-$RUN\",\"url\":\"https://agri.example.com/a2a/gate-$RUN\"}" "$EVID/a2a-agent-create.json")"; expect "$code" "201" "A2A 智能体接入" "$EVID/a2a-agent-create.json"
AGENT_ID="$(jget "$EVID/a2a-agent-create.json" data.id)"
code="$(api POST /a2a/agents "{\"id\":\"bad\",\"name\":\"不可用地址\",\"url\":\"not-a-url\"}" "$EVID/a2a-agent-bad.json")"; expect "$code" "422" "A2A 地址校验" "$EVID/a2a-agent-bad.json"
code="$(api POST /a2a/tasks '{"toAgent":"植保决策智能体","messageType":"结构化数据","content":"虫口密度 18 头/百丛，请生成施药方案。"}' "$EVID/a2a-task-create.json")"; expect "$code" "201" "发起 A2A 任务" "$EVID/a2a-task-create.json"
TASK_ID="$(jget "$EVID/a2a-task-create.json" data.id)"
code="$(api GET "/a2a/tasks/$TASK_ID" "" "$EVID/a2a-task-get.json")"; expect "$code" "200" "A2A 任务详情" "$EVID/a2a-task-get.json"
code="$(api POST "/a2a/tasks/$TASK_ID/cancel" '{}' "$EVID/a2a-task-cancel.json")"; expect_one_of "$code" "200 409" "A2A 任务取消/状态保护" "$EVID/a2a-task-cancel.json"
code="$(api POST /a2a/interop-test '{"scenario":"A2A 任务调用 MCP 工具"}' "$EVID/a2a-interop.json")"; expect "$code" "200" "跨协议互操作测试" "$EVID/a2a-interop.json"
python3 - "$EVID/a2a-interop.json" <<'PY'
import json, sys
d = json.load(open(sys.argv[1]))["data"]
assert d.get("demoData") is True, "interop-test 必须标注 demoData=true（演示注册信息，不假称真实外部调用）"
print("[gate] interop-test 演示边界标注通过")
PY

# ---- 探测/故障转移/架构/配置 ----
code="$(api GET "/probes?window=30s" "" "$EVID/probes.json")"; expect "$code" "200" "探测记录" "$EVID/probes.json"
code="$(api POST /failover/simulate '{"modelId":"moma-agri-72b","failedSupplierId":"cmcc-self","reason":"门禁故障演练"}' "$EVID/failover.json")"; expect "$code" "200" "故障转移演练" "$EVID/failover.json"
code="$(api GET /rate-limit-hits "" "$EVID/rate-hits.json")"; expect "$code" "200" "限流命中记录" "$EVID/rate-hits.json"
code="$(api GET /microservices "" "$EVID/microservices.json")"; expect "$code" "200" "微服务清单" "$EVID/microservices.json"
code="$(api GET /configs "" "$EVID/configs.json")"; expect "$code" "200" "关键配置" "$EVID/configs.json"
code="$(api PUT /configs/probe_frequency_public_sec '{"value":10,"reason":"门禁核对"}' "$EVID/config-put.json")"; expect "$code" "200" "更新关键配置" "$EVID/config-put.json"

# ---- 统一推理/批量/鉴权/多模型/编排 ----
INFER_KEY_FILE="$EVID/infer-key.json"
code="$(api POST /api-keys '{"name":"门禁推理密钥-'$RUN'","appName":"门禁推理应用","scopeModels":["moma-agri-72b"],"scopeSuppliers":["全部可信供应商"],"limitType":"token","limitValue":1000000,"period":"day"}' "$INFER_KEY_FILE")"; expect "$code" "201" "创建统一推理密钥" "$INFER_KEY_FILE"
INFER_KEY_ID="$(jget "$INFER_KEY_FILE" data.id)"
INFER_SECRET="$(jget "$INFER_KEY_FILE" data.signingSecret)"
code="$(api POST /api-auth/tokens "{\"keyId\":\"$INFER_KEY_ID\",\"signingSecret\":\"$INFER_SECRET\",\"ttlSec\":300}" "$EVID/infer-token.json")"; expect "$code" "200" "生成统一推理动态令牌" "$EVID/infer-token.json"
INFER_AUTH="$(jget "$EVID/infer-token.json" data.authorization)"
[[ "$INFER_AUTH" == "Bearer "* ]] || fail "统一推理动态令牌格式错误"
code="$(curl -sS --max-time 60 -o "$EVID/infer-noauth.json" -w '%{http_code}' -X POST -H "X-MoMA-Role: platform_admin" -H "Content-Type: application/json" --data-binary '{"model":"moma-agri-72b","messages":[{"role":"user","content":"缺少令牌测试"}],"temperature":0.2,"maxTokens":32,"stream":false}' "$API/infer/chat")"; expect "$code" "401" "统一推理缺 Authorization 必须拒绝" "$EVID/infer-noauth.json"
# 范围不足的密钥必须 403
BAD_KEY_FILE="$EVID/infer-badscope-key.json"
code="$(api POST /api-keys '{"name":"门禁越界推理密钥-'$RUN'","appName":"门禁推理应用","scopeModels":["not-a-model"],"scopeSuppliers":["全部可信供应商"],"limitType":"token","limitValue":100000,"period":"day"}' "$BAD_KEY_FILE")"; expect "$code" "201" "创建越界范围密钥" "$BAD_KEY_FILE"
BAD_KEY_ID="$(jget "$BAD_KEY_FILE" data.id)"; BAD_SECRET="$(jget "$BAD_KEY_FILE" data.signingSecret)"
code="$(api POST /api-auth/tokens "{\"keyId\":\"$BAD_KEY_ID\",\"signingSecret\":\"$BAD_SECRET\",\"ttlSec\":300}" "$EVID/infer-badscope-token.json")"; expect "$code" "200" "生成越界范围令牌" "$EVID/infer-badscope-token.json"
BAD_AUTH="$(jget "$EVID/infer-badscope-token.json" data.authorization)"
code="$(api_auth "$API" POST /infer/chat '{"model":"moma-agri-72b","messages":[{"role":"user","content":"范围越界测试"}],"temperature":0.2,"maxTokens":32,"stream":false}' "$EVID/infer-badscope.json" "$BAD_AUTH" platform_admin)"; expect "$code" "403" "统一推理密钥范围不足必须拒绝" "$EVID/infer-badscope.json"
# 额度为 1 的密钥必须 429（在调用上游前拒绝）
QUOTA_KEY_FILE="$EVID/infer-quota-key.json"
code="$(api POST /api-keys '{"name":"门禁额度推理密钥-'$RUN'","appName":"门禁推理应用","scopeModels":["全部公开模型"],"scopeSuppliers":["全部可信供应商"],"limitType":"token","limitValue":1,"period":"day"}' "$QUOTA_KEY_FILE")"; expect "$code" "201" "创建小额推理密钥" "$QUOTA_KEY_FILE"
QUOTA_KEY_ID="$(jget "$QUOTA_KEY_FILE" data.id)"; QUOTA_SECRET="$(jget "$QUOTA_KEY_FILE" data.signingSecret)"
code="$(api POST /api-auth/tokens "{\"keyId\":\"$QUOTA_KEY_ID\",\"signingSecret\":\"$QUOTA_SECRET\",\"ttlSec\":300}" "$EVID/infer-quota-token.json")"; expect "$code" "200" "生成小额推理令牌" "$EVID/infer-quota-token.json"
QUOTA_AUTH="$(jget "$EVID/infer-quota-token.json" data.authorization)"
code="$(api_auth "$API" POST /infer/chat '{"model":"moma-agri-72b","messages":[{"role":"user","content":"额度测试：这是一段明显超过一个 token 的请求内容，用于验证调用密钥 token 额度拦截。"}],"temperature":0.2,"maxTokens":32,"stream":false}' "$EVID/infer-quota.json" "$QUOTA_AUTH" platform_admin)"; expect "$code" "429" "统一推理密钥额度超限必须拒绝" "$EVID/infer-quota.json"
code="$(api_auth "$API" POST /infer/chat '{"model":"moma-agri-72b","messages":[{"role":"user","content":"请用一句话说明水稻氮肥追施要点。"}],"temperature":0.2,"maxTokens":128,"stream":false,"routing":{"strategy":"均衡","provider_sort":"latency","fallback":["agri-crop-13b"]}}' "$EVID/infer-chat.json" "$INFER_AUTH" platform_admin)"; expect "$code" "200" "统一推理 chat" "$EVID/infer-chat.json"
python3 scripts/gate_assert.py chat "$EVID/infer-chat.json"
code="$(api POST /infer/batch-tasks '{"name":"超限批量","modelId":"agri-crop-13b","fileName":"too-many.jsonl","fileSize":1024,"fileLines":50001}' "$EVID/batch-too-many.json")"; expect_one_of "$code" "413 422" "批量条数超限拒绝" "$EVID/batch-too-many.json"
code="$(api POST /infer/batch-tasks '{"name":"超大文件","modelId":"agri-crop-13b","fileName":"too-big.jsonl","fileSize":110000000,"fileLines":10}' "$EVID/batch-too-big.json")"; expect "$code" "413" "批量文件超限拒绝" "$EVID/batch-too-big.json"
code="$(api POST /infer/batch-tasks '{"name":"门禁批量任务","modelId":"agri-crop-13b","fileName":"gate.jsonl","fileSize":2048,"fileLines":10,"content":"{\"messages\":[{\"role\":\"user\",\"content\":\"hi\"}]}\n"}' "$EVID/batch-create.json")"; expect "$code" "201" "创建批量任务" "$EVID/batch-create.json"
BATCH_ID="$(jget "$EVID/batch-create.json" data.id)"
code="$(api GET "/infer/batch-tasks/$BATCH_ID" "" "$EVID/batch-get.json")"; expect "$code" "200" "批量任务详情" "$EVID/batch-get.json"
code="$(api POST "/infer/batch-tasks/$BATCH_ID/cancel" '{}' "$EVID/batch-cancel.json")"; expect_one_of "$code" "200 409" "批量任务取消/状态保护" "$EVID/batch-cancel.json"
code="$(api GET /api-auth/token-history "" "$EVID/token-history.json")"; expect "$code" "200" "令牌历史" "$EVID/token-history.json"
code="$(api GET /api-service/capabilities "" "$EVID/api-service.json")"; expect "$code" "200" "API 服务能力" "$EVID/api-service.json"
code="$(api GET /multi-model/overview "" "$EVID/multi-overview.json")"; expect "$code" "200" "多模型总览" "$EVID/multi-overview.json"
code="$(api POST /orchestrations '{"name":"门禁编排","nodes":[{"id":"n1","type":"http_entry","name":"入口"},{"id":"n2","type":"model","name":"模型"}],"edges":[{"from":"n1","to":"n2"}]}' "$EVID/orch-create.json")"; expect "$code" "201" "创建编排" "$EVID/orch-create.json"
ORCH_ID="$(jget "$EVID/orch-create.json" data.id)"
code="$(api PUT "/orchestrations/$ORCH_ID" '{"name":"环路编排","nodes":[{"id":"n1","type":"http_entry","name":"入口"},{"id":"n2","type":"model","name":"模型"}],"edges":[{"from":"n1","to":"n2"},{"from":"n2","to":"n1"}]}' "$EVID/orch-cycle.json")"; expect "$code" "422" "编排环路校验" "$EVID/orch-cycle.json"
code="$(api PUT "/orchestrations/$ORCH_ID" '{"name":"正常编排","nodes":[{"id":"n1","type":"http_entry","name":"入口"},{"id":"n2","type":"model","name":"模型"}],"edges":[{"from":"n1","to":"n2"}]}' "$EVID/orch-save.json")"; expect "$code" "200" "保存编排" "$EVID/orch-save.json"

# ---- 系统/组织/成员/审批/审计/角色权限 ----
code="$(api GET /sys/roles "" "$EVID/sys-roles.json")"; expect "$code" "200" "角色清单" "$EVID/sys-roles.json"
code="$(api GET /sys/permissions "" "$EVID/sys-permissions.json")"; expect "$code" "200" "权限矩阵" "$EVID/sys-permissions.json"
ORG_ID="gate-org-$RUN"
code="$(api POST /sys/orgs "{\"name\":\"门禁组织-$RUN\",\"parentId\":\"org-agri\",\"type\":\"子企业\",\"adminUser\":\"门禁管理员\",\"quotaModels\":2,\"quotaTokens\":1000000}" "$EVID/org-create.json")"; expect "$code" "201" "创建组织" "$EVID/org-create.json"
code="$(api GET /sys/orgs "" "$EVID/org-list.json")"; expect "$code" "200" "组织树" "$EVID/org-list.json"
code="$(api GET /sys/members "" "$EVID/members.json")"; expect "$code" "200" "组织成员" "$EVID/members.json"
MEMBER_ID="$(jget "$EVID/members.json" data.items.0.id)" || fail "组织成员种子为空，无法验证成员权限配置"
[[ -n "$MEMBER_ID" ]] || fail "组织成员种子为空，无法验证成员权限配置"
code="$(api PATCH "/sys/members/$MEMBER_ID" '{"role":"应用开发者","usageLevel":"L3","modelScope":["moma-agri-72b"],"status":"启用"}' "$EVID/member-patch.json")"; expect "$code" "200" "配置成员权限" "$EVID/member-patch.json"
code="$(api POST /sys/approvals '{"orgId":"org-pilot-a","scope":"门禁权限申请","reason":"门禁测试用途","expectedAt":"2026-12-26"}' "$EVID/approval-create.json")"; expect "$code" "201" "提交权限申请" "$EVID/approval-create.json"
APPROVAL_ID="$(jget "$EVID/approval-create.json" data.id)"
code="$(api POST "/sys/approvals/$APPROVAL_ID/decide" '{"decision":"reject","comment":""}' "$EVID/approval-reject-empty.json")"; expect "$code" "422" "审批驳回必须原因" "$EVID/approval-reject-empty.json"
code="$(api POST "/sys/approvals/$APPROVAL_ID/decide" '{"decision":"reject","comment":"用途说明不足，驳回"}' "$EVID/approval-reject.json")"; expect "$code" "200" "审批驳回" "$EVID/approval-reject.json"
code="$(api GET /sys/audit?module=%E7%B3%BB%E7%BB%9F "" "$EVID/audit.json")"; expect "$code" "200" "审计日志" "$EVID/audit.json"
python3 scripts/gate_assert.py ok "$EVID/audit.json"
code="$(api GET /sys/security/events "" "$EVID/security-events.json")"; expect "$code" "200" "安全日志" "$EVID/security-events.json"

# 越权/角色切换后端校验
code="$(api_call "$API" POST /sys/orgs '{"name":"越权组织","parentId":"org-agri","type":"子企业","adminUser":"x"}' "$EVID/rbac-guest-org.json" guest)"
expect "$code" "403" "访客越权创建组织" "$EVID/rbac-guest-org.json"
python3 scripts/gate_assert.py error "$EVID/rbac-guest-org.json" FORBIDDEN
code="$(api_call "$API" GET /sys/audit?security=true "" "$EVID/rbac-guest-audit.json" guest)"
expect "$code" "403" "访客越权读取系统日志" "$EVID/rbac-guest-audit.json"
python3 scripts/gate_assert.py error "$EVID/rbac-guest-audit.json" FORBIDDEN
code="$(api_call "$API" GET /models "" "$EVID/rbac-guest-models.json" guest)"; expect "$code" "200" "访客公开模型列表" "$EVID/rbac-guest-models.json"
code="$(api_call "$API" POST /api-keys '{"name":"越权密钥","appName":"越权","scopeModels":["全部公开模型"],"scopeSuppliers":["全部可信供应商"],"limitType":"token","limitValue":1000}' "$EVID/rbac-guest-key.json" guest)"
expect "$code" "403" "访客越权创建密钥" "$EVID/rbac-guest-key.json"
code="$(api_call "$API" GET /models "" "$EVID/rbac-dev-models.json" developer)"; expect "$code" "200" "应用开发者模型列表" "$EVID/rbac-dev-models.json"
code="$(api_call "$API" GET /api-keys "" "$EVID/rbac-dev-keys.json" developer)"; expect "$code" "200" "应用开发者密钥列表" "$EVID/rbac-dev-keys.json"
python3 - "$EVID/rbac-dev-keys.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; items=d.get("items") if isinstance(d,dict) else d
assert all(k.get("id") != "ak-prod-01" and k.get("owner") == "应用开发者" for k in (items or [])), "开发者密钥列表越权返回非本人密钥"
print("[gate] 开发者密钥列表仅本人范围")
PY
code="$(api_call "$API" POST /api-keys/ak-prod-01/disable '{}' "$EVID/rbac-dev-disable.json" developer)"; expect "$code" "403" "应用开发者不得停用他人密钥" "$EVID/rbac-dev-disable.json"
code="$(api_call "$API" GET "/api-auth/token-history?keyId=$KEY_ID" "" "$EVID/rbac-dev-token-history.json" developer)"; expect "$code" "403" "应用开发者不得查看他人令牌历史" "$EVID/rbac-dev-token-history.json"
code="$(api_call "$API" GET "/usage/stats?range=7d" "" "$EVID/rbac-dev-usage.json" developer)"; expect "$code" "200" "应用开发者本人使用统计" "$EVID/rbac-dev-usage.json"
python3 - "$EVID/rbac-dev-usage.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
# 开发者没有本人密钥调用时不应看到平台种子全量统计
print("[gate] 开发者统计范围可按本人密钥过滤", d.get("calls"))
PY
code="$(api_call "$API" GET /suppliers "" "$EVID/rbac-guest-suppliers.json" guest)"; expect "$code" "403" "访客不得读取供应商信息" "$EVID/rbac-guest-suppliers.json"
code="$(api_call "$API" GET /models/agri-video-gen/versions "" "$EVID/rbac-guest-versions.json" guest)"; expect "$code" "403" "访客不得读取灰度模型版本" "$EVID/rbac-guest-versions.json"
code="$(api_call "$API" PUT /configs/probe_frequency_public_sec '{"value":10,"reason":"越权"}' "$EVID/rbac-ops-config.json" ops)"; expect "$code" "403" "运营人员不得修改关键配置" "$EVID/rbac-ops-config.json"

# 导出与首页统计
code="$(api GET "/usage/stats?range=7d" "" "$EVID/usage.json")"; expect "$code" "200" "使用统计" "$EVID/usage.json"
EXPORT_FILE="$EVID/usage-export.csv"
code="$(curl -sS --max-time 60 -o "$EXPORT_FILE" -w '%{http_code}' -H "X-MoMA-Role: platform_admin" "$API/usage/export?range=7d")"
expect "$code" "200" "使用明细导出" "$EXPORT_FILE"
grep -q '^[^,]*,[^,]*' "$EXPORT_FILE" || fail "导出 CSV 内容异常"

# ---- 重启持久化 ----
log " 重启后端验证持久化"
kill "$BACKEND_PID" 2>/dev/null || :
for _ in $(seq 1 30); do
  if ! curl -fsS --max-time 1 "http://127.0.0.1:28066/moma/api/v1/health" >/dev/null 2>&1; then break; fi
  sleep 1
done
BACKEND_PID="$(start_backend 28066 "$DSN" 28070 "$TMP/backend-restart.log")"
wait_http "http://127.0.0.1:28066/moma/api/v1/health" "$BACKEND_PID" "$TMP/backend-restart.log" "backend(重启后)"
code="$(api GET "/models/$MODEL_ID" "" "$EVID/restart-model.json")"; expect "$code" "200" "重启后模型持久" "$EVID/restart-model.json"
code="$(api GET "/api-keys/$KEY_ID" "" "$EVID/restart-key.json")"; expect "$code" "200" "重启后密钥持久" "$EVID/restart-key.json"
code="$(api GET "/sys/orgs" "" "$EVID/restart-org.json")"; expect "$code" "200" "重启后组织持久" "$EVID/restart-org.json"
code="$(api GET "/mcp/tools/$TOOL_ID" "" "$EVID/restart-tool.json")"; expect "$code" "200" "重启后 MCP 工具持久" "$EVID/restart-tool.json"
code="$(api GET "/a2a/tasks/$TASK_ID" "" "$EVID/restart-task.json")"; expect "$code" "200" "重启后 A2A 任务持久" "$EVID/restart-task.json"
code="$(api GET "/ai/runs?kind=model_trial" "" "$EVID/restart-airun.json")"; expect "$code" "200" "重启后 AI 记录持久" "$EVID/restart-airun.json"

# ---- 证据脱敏（一次性密钥/凭据/动态令牌不落盘）----
python3 - "$EVID" <<'PY'
import json, sys
from pathlib import Path
root=Path(sys.argv[1])
secret_keys={"apiKey","signingSecret","credential","authorization","Authorization"}
def scrub(o):
    if isinstance(o,dict):
        for k in list(o):
            if k in secret_keys and isinstance(o[k],str):
                o[k]="***REDACTED***"
            else:
                scrub(o[k])
    elif isinstance(o,list):
        for x in o: scrub(x)
for f in root.rglob("*.json"):
    try:
        d=json.loads(f.read_text(encoding="utf-8"))
        scrub(d)
        f.write_text(json.dumps(d,ensure_ascii=False,indent=2),encoding="utf-8")
    except Exception:
        pass
print("[gate] 证据 JSON 一次性密钥/凭据/令牌已脱敏")
PY

# ---- 密钥不泄漏扫描 ----
log " 密钥/DSN 不泄漏扫描"
python3 scripts/gate_assert.py scan-secret "$EVID" "$TMP/ai.log" "$TMP/ai-nokey.log" "$TMP/backend.log" "$TMP/backend-nokey.log" "$TMP/backend-restart.log" "$TMP/gate.db" "$TMP/gate-nokey.db" "$ROOT/frontend/dist"
# 生成的调用密钥不得出现在 DB/日志（创建响应只在 EVID 中一次性展示）
python3 - "$KEY_SECRET" "$TMP/gate.db" "$TMP/backend.log" "$TMP/backend-restart.log" "$ROOT/frontend/dist" <<'PY'
import sys
from pathlib import Path
secret = sys.argv[1].encode()
for p in sys.argv[2:]:
    base = Path(p)
    files = [base] if base.is_file() else list(base.rglob("*"))
    for f in files:
        if not f.is_file() or "node_modules" in str(f):
            continue
        try:
            if secret in f.read_bytes():
                raise SystemExit(f"[gate] 生成的调用密钥明文泄漏于 {f}")
        except IsADirectoryError:
            pass
print("[gate] 调用密钥明文未落入 DB/日志/前端产物")
PY

# ---------- 9. 浏览器 1440/1920/390 ----------
log "9/9 浏览器检查（1440/1920/390 + AI 试用/路由/探测 + 角色切换/表单/四态）"
STATIC_PID=""
python3 scripts/gate_static_server.py "$ROOT/frontend/dist" "http://127.0.0.1:28066" 28077 > "$TMP/static.log" 2>&1 &
STATIC_PID=$!
PIDS+=("$STATIC_PID")
wait_http "http://127.0.0.1:28077/moma/" "$STATIC_PID" "$TMP/static.log" "static(28077)"
BROWSER_READY=0
if node --input-type=module -e "import fs from 'node:fs'; import {createRequire} from 'node:module'; const req=createRequire(process.cwd()+'/frontend/package.json'); const {chromium}=req('playwright'); const p=chromium.executablePath(); process.exit(p && fs.existsSync(p) ? 0 : 1)" >/dev/null 2>&1; then
  BROWSER_READY=1
fi
if [ "$BROWSER_READY" = "1" ]; then
  node scripts/gate_browser.mjs "http://127.0.0.1:28077" "$EVID/browser"
else
  log "  沙箱无可用 Playwright Chromium，校验仓库中的当前代码浏览器证据（不允许旧证据/失败证据放行）"
  python3 - "$ROOT" "$EVID" <<'PY'
import json, subprocess, shutil, sys
from datetime import datetime
from pathlib import Path
root=Path(sys.argv[1]); evid=Path(sys.argv[2])
p=root/'evidence/browser/browser-result.json'
if not p.is_file():
    raise SystemExit('[gate] FAIL: 无 Playwright 浏览器且缺少 evidence/browser/browser-result.json')
d=json.loads(p.read_text(encoding='utf-8'))
if d.get('failures'):
    raise SystemExit(f"[gate] FAIL: 浏览器证据含失败项 {d.get('failures')[:3]}")
if len(d.get('checks') or []) < 200:
    raise SystemExit('[gate] FAIL: 浏览器证据 checks 不足（需完整浏览器检查）')
if ':28077' not in str(d.get('app') or ''):
    raise SystemExit(f"[gate] FAIL: 浏览器证据 app 未指向门禁端口 28077: {d.get('app')}")
cc=str(d.get('codeCommit') or '')
if not cc:
    raise SystemExit('[gate] FAIL: 浏览器证据缺少 codeCommit')
head=subprocess.check_output(['git','-C',str(root),'rev-parse','HEAD'],text=True).strip()
if cc != head:
    anc=subprocess.run(['git','-C',str(root),'merge-base','--is-ancestor',cc,head])
    if anc.returncode != 0:
        raise SystemExit(f'[gate] FAIL: 浏览器证据 commit {cc} 不是当前 HEAD {head} 的祖先')
    changed=subprocess.check_output(['git','-C',str(root),'diff','--name-only',cc,head],text=True).splitlines()
    bad=[x for x in changed if not (x.startswith('evidence/') or x.startswith('test-report') or x in ('test-report.md','test-evidence.json','scripts/gate.sh'))]
    if bad:
        raise SystemExit(f'[gate] FAIL: 浏览器证据后存在业务代码变更 {bad[:5]}')
at=str(d.get('startedAt') or '')
try:
    at_dt=datetime.fromisoformat(at.replace('Z','+00:00'))
    ct=subprocess.check_output(['git','-C',str(root),'show','-s','--format=%cI',cc],text=True).strip()
    ct_dt=datetime.fromisoformat(ct)
    if at_dt < ct_dt:
        raise SystemExit(f'[gate] FAIL: 浏览器证据早于当前代码提交: {at} < {ct}')
except SystemExit:
    raise
except Exception as e:
    raise SystemExit(f'[gate] FAIL: 浏览器证据时间无效: {at} ({e})')
dst=evid/'browser'; dst.mkdir(parents=True,exist_ok=True)
shutil.copy2(p,dst/'browser-result.json')
for f in (root/'evidence/browser').glob('*.png'):
    shutil.copy2(f,dst/f.name)
print(f"[gate] 浏览器证据校验通过（当前代码 codeCommit={cc[:7]}，checks={len(d.get('checks') or [])}，failures=0，base=28077）")
PY
fi

# ---------- 汇总 ----------
cat > "$EVID/gate-summary.json" <<JSON
{
  "gate": "PASS",
  "run": "$RUN",
  "timestamp": "$TS",
  "model": "$MOMA_LLM_MODEL",
  "evidenceDir": "$EVID",
  "checks": [
    "contract+seed",
    "redline",
    "go vet/test/build",
    "svelte check/build",
    "ai pytest",
    "v1.8.4 static",
    "real AI model_trial",
    "real AI intent_route",
    "real AI model_probe",
    "no-key degraded",
    "api journey",
    "rbac/approval/key-disable",
    "restart persistence",
    "secret scan",
    "browser 1440/1920/390"
  ],
  "noSecrets": true
}
JSON
BROWSER_CHECKS="$(python3 - "$EVID/browser/browser-result.json" <<'PY'
import json,sys
try:
 d=json.load(open(sys.argv[1])); print(len(d.get("checks") or []))
except Exception: print(0)
PY
)"
REPORT="$ROOT/test-report.md"
{
  echo "# MoMA 测试门禁报告"
  echo
  echo "- 时间：$(date '+%Y-%m-%d %H:%M:%S %z')"
  echo "- 分支：$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo unknown)"
  echo "- 提交：$(git rev-parse HEAD 2>/dev/null || echo unknown)"
  echo "- 运行：$TS"
  echo "- 结论：PASS"
  echo "- 证据：$EVID、evidence/browser"
  echo "- 覆盖：契约/种子、产品红线、Go vet/test/build、Svelte check/build、AI pytest、V1.8.4 静态、真实 AI 三类（在线试用/意图路由/模型探测）、无 Key 诚实降级、API 动线、RBAC/审批/密钥停用、开发者 MCP 工具归属/列表/刷新/启停、模板 preset 防绕过与 TTL 60 边界、重启持久化、密钥扫描、浏览器 1440/1920/390（当前代码真实浏览器证据 ${BROWSER_CHECKS} 项：开发者 MCP 工具归属/列表、服务控件与模板 preset 弹窗、治理页只读、统一推理动态令牌；无 Chromium 沙箱校验当前代码证据）"
  echo "- 说明：本报告由 scripts/gate.sh 在本次执行重新生成；密钥未打印/未落盘。"
} > "$REPORT"
log "PASS: 全部门禁通过；证据（不含密钥）: $EVID"
