# MoMA 开放平台 · 运行手册（Runbook）

## 1. 环境变量（不在仓库/日志/响应写真实值）

| 变量 | 默认/示例 | 说明 |
|---|---|---|
| `MOMA_ADDR` | `:18150` | 产品后端监听地址（sandbox gate 常用 `:28066`） |
| `MOMA_AI_ADDR` | `:18151` | AI 服务监听（sandbox gate `:28070`） |
| `MOMA_AI_BASE_URL` | `http://127.0.0.1:18151` | 后端访问 AI 服务基址（容器内 `http://ai:18151`） |
| `MOMA_DB_DSN` | MySQL `moma` / SQLite 文件 | 生产 `mysql` 库 `moma`，utf8mb4；测试 `file:gate.db?cache=shared` |
| `MOMA_DB_DRIVER` | `mysql`（测试 `sqlite`） | GORM 方言 |
| `MOMA_LLM_API_KEY` | （test 节点注入，**必填于真实 AI 门禁**） | DeepSeek 网关 Key；仅 AI 进程读取；不得入库/日志/响应 |
| `MOMA_LLM_BASE_URL` | OpenAI 兼容网关地址 | 真实模型调用 base URL（默认按平台网关配置） |
| `MOMA_LLM_MODEL` | `deepseek-v4.1-flash` | 实际调用/展示模型名 |
| `MOMA_SECRET_ENC_KEY` | 可选 | 调用密钥签名密钥/MCP 凭据加密（缺失时使用进程内派生，不落明文） |
| `MOMA_ALLOW_EXTERNAL` | `false` | 外部 MCP/A2A/供应商真实网络调用开关，默认关闭（仅演示登记） |
| `MOMA_SEED_ONLY` | `1` 时仅灌种退出 | 配合 `--seed-only` 使用 |
| `MOMA_GATE_BACKEND_URL` | `http://127.0.0.1:28066` | gate 可复用已启动后端 |
| `MOMA_GATE_AI_URL` | `http://127.0.0.1:28070` | gate 可复用已启动 AI |
| `MOMA_GATE_NO_KEY_AI_URL` | `http://127.0.0.1:28071` | 无 Key 降级校验用的第二 AI 实例 |

## 2. 本地开发

```bash
# 后端（SQLite 测试）
cd backend && GOFLAGS=-buildvcs=false MOMA_DB_DRIVER=sqlite MOMA_DB_DSN=file:dev.db?cache=shared \
  MOMA_ADDR=:18150 MOMA_AI_BASE_URL=http://127.0.0.1:18151 go run ./cmd/server

# AI（真实调用需 env 注入；不要写进文件）
cd ai && . .venv/bin/activate && MOMA_AI_ADDR=:18151 \
  MOMA_LLM_API_KEY="$MOMA_LLM_API_KEY" MOMA_LLM_BASE_URL="$MOMA_LLM_BASE_URL" MOMA_LLM_MODEL=deepseek-v4.1-flash \
  uvicorn app.main:app --host 0.0.0.0 --port 18151

# 前端（base /moma/，Vite 代理 /moma/api）
cd frontend && npm ci --no-audit --no-fund --registry=https://registry.npmmirror.com && npm run dev
```

## 3. 测试/门禁（严格，失败即非零）

```bash
python3 scripts/contract.py check            # 契约/必需路径/openapi/delivery 一致
bash scripts/seed-demo.sh --check            # 种子完整性/演示边界/无密钥
bash scripts/ci.sh                           # contract + gate
MOMA_LLM_API_KEY=... bash scripts/gate.sh    # 必须注入 Key；缺 Key 直接失败
```

`scripts/gate.sh` 覆盖：种子/演示边界；Go vet/test/build；Svelte check/build；AI pytest；红线 grep（LoopForge/流水线/Stage 1/阶段一/STEP 1-5/`{@html}`/mock/stub/TODO/待实现/待开发/非真实模型；允许 MCP/A2A/Agent/智能体）；V1.8.4 tokens/组件/四态/滚动/响应式/角色切换；**真实 AI 三类**（模型在线试用/意图路由/模型探测，校验 `status=ok`、`degraded=false`、`needsReview=true`、模型名、耗时>0、token>0、非 mock）及无 Key 降级；API 动线（模型/供应商/密钥/意图/工具/智能体/任务/组织/审计/角色/配置/AI 记录/重启持久/健康/错误/审批/越权/批量超限/编排）；浏览器 1440/1920/390；日志/DB/响应无密钥。不得 `|| true`、不得改种子、不得伪造证据。

浏览器检查依赖 `frontend/node_modules/playwright`（或全局 `playwright`）。若环境没有 Chromium，先执行 `npx playwright install chromium` 再跑 gate；gate 不允许跳过浏览器检查。证据输出到 `evidence/`/`test-report/`，**不提交到仓库**。

## 4. 生产部署（30007 /moma/）

```bash
cp deploy/.env.example deploy/.env   # 填 MOMA_LLM_* / MOMA_DB_DSN / 可选加密 Key（勿提交）
docker compose -f deploy/docker-compose.yml config
bash scripts/deploy-server.sh        # build + up + migrate + seed + healthcheck
bash scripts/healthcheck.sh
```

- nginx 监听 30007：`/moma/` → 前端静态（`try_files ... /moma/index.html`）；`/moma/api/` → `http://backend:18150/moma/api/`。
- 数据库：MySQL 8 库 `moma`，共享 personnel-mysql 实例；`scripts/seed-demo.sh` 空库幂等灌入 `data/seed/`（演示数据标注，不修改既有口径）。
- 回滚：保留上一版前端静态与 backend/ai 镜像；数据库迁移只增不删；配置变更写审计。
- 健康：`curl -fsS http://127.0.0.1:30007/moma/`、`/moma/api/v1/health`、AI `/health`；`scripts/healthcheck.sh` 退出码非零即告警。

## 5. 打包/发布

```bash
bash scripts/package.sh              # dist/moma-open-platform-v1.tar.gz（源码+构建产物；排除 evidence/test-report/node_modules/.venv/env）
MOMA_PUBLISH_CONFIRM=1 bash scripts/publish.sh   # 构建前端并发布静态/触发部署；未确认则拒绝
```

证据/测试报告随流程提交到证据分支或交付报告目录，不进入产品仓库；不提交 `.env`、Key、DSN、Authorization。

## 6. 故障处置

| 现象 | 排查 | 处置 |
|---|---|---|
| `/health` `ai=degraded` | AI 进程 env 是否注入；上游连通/超时 | 检查 env（不打印值）、网关与模型名；无 Key 时页面/API 应 `degraded=true` 且规则可用 |
| AI 返回 degraded | 无 Key、30s 超时、非 2xx、非法 JSON/空回复 | 查看 `ai_runs.degraded_reason`/`requestId`；不得手工伪造结果或兜底文案 |
| 模型试用/探测失败 | `ai_runs`、AI 日志、网络；探测 `probes.error` | 保留失败记录与原因；连续失败触发告警；禁止用种子指标覆盖 |
| 429 限流 | `rate_limit_hits`、RPM/TPM 策略、特殊策略 | 按 `Retry-After` 重试；调整策略需审计；批量任务不受实时限流 |
| 越权/密钥停用 403 | `audit_events(security=true)`、`api_keys.status` | 校验角色/密钥；停用不可逆，重新创建/轮换密钥 |
| 重启后数据丢失 | `MOMA_DB_DSN` 指向临时文件/未挂载卷；seed 覆盖 | 使用持久卷/MySQL；seed 仅空库幂等；检查迁移 |
| 前端溢出/滚动截断 | 1440/1920/390 浏览器；`.panel-scroll` 子项 `flex:0 0 auto`；`padding-bottom:32px` | 按 `docs/ui-spec.md` 修正；gate 浏览器检查复验 |
| 红线词/死控件 | gate grep/浏览器 | 替换为真实实现或明确禁用原因；不得削弱 gate |

## 7. 数据与证据边界

- 演示数据：模型指标/供应商/密钥（脱敏）/意图/工具/智能体/任务/组织/权限/模板/告警/统计等，来自原型与 `data/seed/`，页面标注“演示数据 · 2026-12”。
- 真实推理：模型在线试用、意图识别与路由预演、模型探测，页面/API 展示实际模型、耗时、token、状态、降级、需人工复核、边界。
- 证据：gate 输出 `evidence/gate-*.json`（AI 三类、无 Key 降级、API 动线、浏览器、密钥扫描），仅含脱敏信息/requestId/指标，不得含 `MOMA_LLM_API_KEY`、Authorization、DSN。
