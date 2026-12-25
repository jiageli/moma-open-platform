# MoMA 开放平台 · 架构与详细设计（spec 节点冻结版）

> 版本 V1.0 · 2026-12-25。与 `requirement.md`、`openapi.yaml`、`docs/ui-spec.md`、`delivery.yaml` 共同构成实现/测试/验收契约。真源为两份 PRD、原型、设计系统 V1.8.4、`data/seed/`。

## 1. 总体架构

```
[Browser SPA Svelte5/TS/Vite  base=/moma/  port 30007 via nginx]
        │  /moma/api/v1 (JSON envelope; X-MoMA-Role; 无登录演示模式)
        ▼
[nginx :30007] ── /moma/ → frontend static
        └──────── /moma/api/ → backend :18150
[Go 1.23 + Gin + GORM :18150]  (产品后端；sandbox gate 28066)
   ├─ handler/middleware：requestId、role/RBAC、validation、audit、error envelope
   ├─ service：规则候选/路由/状态机/限流/密钥哈希/HMAC 令牌/批量/编排
   ├─ repository：MySQL 8 `moma`（生产，personnel-mysql 共享实例）；测试 SQLite
   └─ AI client → FastAPI :18151 (sandbox 28070)  /moma-ai/api/v1/*
[Python 3.11 FastAPI + httpx :18151]
   ├─ POST /moma-ai/api/v1/model-trial     （真实 chat，多轮/参数）
   ├─ POST /moma-ai/api/v1/intent-route    （真实意图分类/路由解释）
   ├─ POST /moma-ai/api/v1/model-probe     （真实探测请求）
   ├─ POST /moma-ai/api/v1/a2a-debug? (可选，须明确演示；默认不伪装)
   └─ LLM：OpenAI 兼容网关，env MOMA_LLM_API_KEY / MOMA_LLM_BASE_URL / MOMA_LLM_MODEL
```

**分层原则**：规则是确定性主链（候选、硬约束、状态机、配额、路由评分），AI 只做语义补充（意图分类/解释、试用对话、探测真实请求）；AI 不修改配置、不写业务状态、不阻塞规则。所有 AI 结果强制 `needsReview=true`。

**演示/真实边界**：`data/seed/` 的 9 模型指标、4 供应商、3 密钥（脱敏）、4 意图、4 MCP 工具、5 A2A 智能体、4 A2A 任务、4 角色及补充组织/模板/规则/告警等均为演示数据（`demoData=true`，页面标注“演示数据 · 2026-12”）；模型在线试用/意图路由/模型探测为真实模型推理（标注实际调用的 `MOMA_LLM_MODEL`）；外部供应商/MCP/A2A 端点仅登记，不发起真实外网调用（明确标注演示注册信息，不假称已调用）。响应 `boundary` 固定包含 `演示数据|真实模型推理|需人工复核`（按接口取相关子集）。

**端口/库/环境变量**：产品 backend `18150`（`MOMA_ADDR=:18150`）、AI `18151`（`MOMA_AI_ADDR=:18151`）；sandbox gate backend `28066`、AI `28070`；nginx/app `30007`，路径 `/moma/`；API `/moma/api/v1`; 生产 MySQL 8 库 `moma`（`MOMA_DB_DSN`，共享 personnel-mysql）、测试 SQLite（`MOMA_DB_DSN=file:...`）；AI env `MOMA_LLM_API_KEY`、`MOMA_LLM_BASE_URL`、`MOMA_LLM_MODEL`（默认 `deepseek-v4.1-flash`）；密钥加密 `MOMA_SECRET_ENC_KEY`（可选，缺失时开发用内存派生且不入库明文）；`MOMA_SEED_ONLY=1` 或 `--seed-only` 用于灌种；`MOMA_ROLE` 可覆盖 demo 角色但优先 `X-MoMA-Role`。禁止将真实 Key/DSN/Authorization 写入镜像、仓库、日志、响应。

## 2. 数据模型（GORM 表；主键/关键字段/约束）

> 所有表含 `created_at/updated_at`；演示种子记录建议带 `demo_data`。JSON 字段用 `TEXT/JSON`；MySQL 8 utf8mb4；SQLite 测试兼容（JSON 存文本）。

| 表 | 关键字段 | 约束/说明 |
|---|---|---|
| `models` | `id`(PK string), `name`, `capability_type`, `input_modality`, `output_modality`, `context_len`, `supplier_id` FK, `version`, `endpoint`, `billing_mode`, `price`, `status`(待校验/灰度/公开上线/即将下线/下线), `tags` JSON, `zdr` bool, `ttft_ms`, `tps`, `uptime`, `score`, `grade`, `description`, `pinned`, `status_reason`, `demo_data` | ID 唯一；状态机校验；灰度不进公开广场；公开广场只读 `公开上线`/`即将下线` |
| `model_versions` | `id`, `model_id` FK, `version`, `notes`, `status`, `created_at` | 同模型多版本并存 |
| `model_evaluations` | `id`, `model_id`, `tech_score`, `effect_score`, `safety_score`, `stability_score`, `total_score`, `grade`, `conclusion`(通过/待改进/不通过), `trigger_type`(常规/即时/人工), `reason`, `evaluator`, `created_at` | 单维<60 触发下架评审；记录不可改 |
| `admission_flows` | `id`, `model_id`, `current_step`(1-6), `status`(进行中/通过/不通过), `applicant`, `created_at`, `updated_at` | 六步：接入申请→材料核验→技术评估→安全审查→协议签署→灰度验证 |
| `admission_steps` | `id`, `flow_id` FK, `step_no`, `name`, `status`, `assignee`, `comment`, `attachment_name`, `decided_at` | 结论/办理人不可修改，仅可追加 |
| `suppliers` | `id`(PK string), `name`, `contact`, `protocol_template`, `policy`, `zdr`(支持/不支持), `status`(启用/停用), `endpoint`, `auth_masked`, `ttft_ms`, `uptime`, `price_strategy`, `demo_data` | 停用不参与路由；凭据只存密文/掩码 |
| `supplier_batches` | `id`, `supplier_id`, `status`, `results` JSON, `created_at` | 逐项结果：成功/失败/待整改+原因 |
| `api_keys` | `id`(PK string), `name`, `app_name`, `key_prefix`, `key_hash`, `secret_enc`, `scope_models` JSON, `scope_suppliers` JSON, `limit_type`(token/calls/credits), `limit_value`, `period`, `status`(启用/停用), `expires_at`, `last_called_at`, `owner_user`, `disabled_at` | 明文仅创建/轮换响应一次；列表 `sk-****xxxx`；停用不可逆 |
| `key_token_history` | `id`, `key_id`, `ttl_sec`, `expires_at`, `result`(成功/失败), `fail_reason`, `created_at` | 不存令牌/签名密钥明文 |
| `route_preferences` | `id`, `name`, `is_default`, `default_model`, `fallback_model`, `strategy`(均衡/成本优先/效果优先), `provider_sort`(延迟/价格/吞吐/平衡), `param_override_disabled`, `cache_enabled`, `zdr_only`, `distill_only`, `content_safety`, `whitelist_mode`(none/white/black/force_white), `whitelist` JSON, `blacklist` JSON, `updated_by` | 保存即时生效；约束冲突 422 |
| `intents` | `code`(PK), `name`, `description`, `target_capability`, `backup_capability`, `enabled`, `created_at` | code 规则 `^[A-Za-z0-9_-]+$`；启停 |
| `mcp_tools` | `id`, `name`, `url`(`mcp://.../sse`), `auth_type`, `auth_secret_enc`, `owner_user`, `skills` JSON, `status`(可用/不可用/握手中), `calls`, `last_error`, `last_handshake_at` | 仅创建者可见；不可用不可调用 |
| `mcp_resources` | `id`, `name`, `kind`(model/agent/tool), `protocol`, `address`, `version`, `capability` JSON, `status`, `created_at` | 协议版本/地址校验 |
| `mcp_templates` | `id`, `name`, `scenario`(种植监测/水肥管理/病虫害防治/气象预警), `kind`(preset/custom), `version`, `description`, `config` JSON, `status`, `visible_scope`, `created_at` | 自定义仅创建者可见；版本化可回退 |
| `mcp_servers` | `id`, `template_id`, `name`, `version`, `instances`, `spec`, `status`, `created_at`, `updated_at` | 扩展/升级/回滚对象（部署目标，亦称 mcp_services） |
| `mcp_deployments` | `id`, `service_id`, `name`, `mode`(one/batch), `order`(sequential/concurrent), `init_config` JSON, `status`(待部署/部署中/部署成功/部署失败/已取消), `progress`, `report` JSON, `created_at`, `finished_at` | 资源校验不通过禁止启动 |
| `mcp_alerts` | `id`, `level`(一级/二级), `type`(性能/资源/日志异常), `target`, `threshold`, `actual`, `status`(待处理/处理中/已处置), `notify_channels` JSON, `handler`, `resolution`, `created_at`, `handled_at` | 处置回写闭环 |
| `mcp_credentials` | `id`, `agent_name`, `cred_prefix`, `cred_hash`, `read_scope` JSON, `execute_scope` JSON, `status`(有效/已吊销), `rotated_at`, `created_at` | 颁发/轮换后仅完整展示一次；吊销需确认 |
| `mcp_route_policies` | `id`, `strategy`(round_robin/least_conn/weighted), `cache_enabled`, `cache_ttl_sec`, `nodes` JSON, `updated_at` | 缓存须设失效周期 |
| `conversion_rules` | `id`, `name`, `source_format`, `target_format`, `scenario`, `mode`(sync/async), `status`, `version`, `config` JSON | 校验后生效；丢失字段显式标记 |
| `a2a_agents` | `id`, `name`, `url`, `version`, `skills` JSON, `message_types` JSON, `capability` JSON(AgentCard), `status`(可用/不可用), `auth_masked`, `last_discovered_at` | 版本不匹配拒绝接入；获取失败标记不可用 |
| `a2a_tasks` | `id`, `from_agent`, `to_agent`, `message_type`(文本/文件/结构化数据), `content`, `status`(submitted/working/completed/failed/canceled), `input_tokens`, `output_tokens`, `total_tokens`, `error`, `created_at`, `updated_at` | 状态不可跳变；超时可查询补取 |
| `probes` | `id`, `model_id`, `dimension` JSON(能力/效能/难易), `frequency_sec`, `window`(30s/1h/1d), `ttft_ms`, `e2e_ms`, `tps`, `availability`, `source`(active/passive), `status`(正常/不可用), `error`, `model_returned`, `prompt_tokens`, `completion_tokens`, `total_tokens`, `probed_at` | 真实探测 source=active；失败保留原因 |
| `ai_runs` | `id`, `kind`(model_trial/intent_route/model_probe), `request_id`, `model_requested`, `model_returned`, `input_excerpt`(截断), `output_excerpt`(截断), `intent`, `confidence`, `l1_type`, `recommended_model`, `candidates` JSON, `reason`, `latency_ms`, `prompt_tokens`, `completion_tokens`, `total_tokens`, `status`(ok/degraded/error), `degraded`, `degraded_reason`, `needs_review`(恒 true), `boundary`, `actor_role`, `created_at` | 不存 Key/Authorization/完整敏感提示；gate 校验有三类记录 |
| `usage_stats` | `id`, `day`, `model_id`, `supplier_id`, `calls`, `success_calls`, `input_tokens`, `output_tokens`, `credits`, `images`, `videos`, `demo_data` | 首页/使用统计同源，支持 7d/30d/1y |
| `call_logs` | `id`, `occurred_at`, `key_id`(掩码), `model_id`, `ttft_ms`, `tps`, `total_tokens`, `credits`, `status` | 明细导出 CSV；不含密钥明文 |
| `batch_tasks` | `id`, `name`, `model_id`, `file_name`, `file_size`, `file_lines`, `status`(queued/running/completed/failed/canceled), `progress`, `success_count`, `failed_count`, `error_file`, `created_at`, `finished_at` | ≤100MB、≤50000 行；非法拒绝 |
| `orchestrations` | `id`, `name`, `nodes` JSON, `edges` JSON, `status`, `updated_by` | 保存前校验入口节点/孤立节点/环路 |
| `orgs` | `id`, `parent_id`, `name`, `type`(集团总部/核心业务板块/子企业), `admin_user`, `quota_models`, `quota_tokens`, `level` | 树三级；层级继承 |
| `users` | `id`, `username`, `display_name`, `org_id`, `role_code`, `usage_level`(L1-L6), `model_scope` JSON, `status`(启用/停用), `created_at` | 角色/组织/限流联动 |
| `roles` | `code`(PK), `name`, `level`(1-4), `description`, `menus` JSON | 四角色；`menus=null` 全量 |
| `role_permissions` | `role_code`, `capability`, `permission`(none/read/operate/operate_ops/manage) | 权限矩阵，唯一联合键 |
| `approvals` | `id`, `applicant`, `org_id`, `scope`, `reason`, `status`(待审批/已通过/已驳回), `reviewer`, `comment`, `created_at`, `decided_at` | 驳回必须原因；结果不可改 |
| `rate_limit_policies` | `id`, `level`(L1-L6), `name`, `rpm`, `tpm`, `applies_to`, `is_special`, `target`, `enabled`, `updated_at` | 特殊优先默认；六档默认 20/100/200/500/1000/协议、1万/5万/10万/30万/80万/协议 |
| `rate_limit_hits` | `id`, `occurred_at`, `target`, `dimension`(RPM/TPM), `current`, `limit`, `retry_after_sec` | 429 重试建议；分钟滚动 |
| `system_configs` | `key`(PK), `value` JSON, `category`, `description`, `updated_by`, `updated_at` | 关键配置（超时/重试/连接池/探测频率/阈值） |
| `audit_events` | `id`, `occurred_at`, `actor`, `role`, `module`, `action`, `content`, `result`(通过/拒绝/失败), `request_id`, `ip`, `security` bool | 全模块关键操作/安全日志；可检索 |

## 3. API 边界（完整定义见 `openapi.yaml`）

- 基础：`GET /moma/api/v1/health`（`{status,db,ai,version}`）、`GET /moma/api/v1/meta`（角色、边界、数据基线、AI 配置状态，不含 Key）、`GET /moma/api/v1/home/summary?range=7d|30d|1y`。
- 生态：`/models` CRUD + `/validate`、`/{id}/evaluate`、`/{id}/admit`、`/{id}/status`、`/{id}/versions`、`/{id}/trial`、`/{id}/probe`；`/suppliers` CRUD + `/batch` + `/{id}/probe`；`/api-keys` CRUD + `/{id}/disable|enable|rotate`；`/routing/preferences` GET/PUT + `/routing/preview`；`/intents` CRUD；`/usage/stats`、`/usage/export`。
- MCP：`/mcp/tools`、`/mcp/resources`、`/mcp/templates`、`/mcp/services/{id}/scale|rollback`、`/mcp/deployments`、`/mcp/alerts`、`/mcp/credentials`、`/mcp/route-policy`、`/mcp/conversions` 与 `/test`。
- A2A：`/a2a/agents`、`/a2a/tasks`、`/a2a/interop-test`。
- 感知与路由：`/probes`、`/failover/simulate`、`/rate-limit-policies`、`/rate-limit-hits`、`/microservices`、`/configs`。
- 推理与鉴权：`/infer/chat`（实时/SSE）、`/infer/batch-tasks`（创建/查询/取消/结果）、`/api-auth/tokens`、`/api-service/capabilities`、`/multi-model/overview`、`/orchestrations`。
- 系统：`/sys/roles`、`/sys/permissions`、`/sys/orgs`、`/sys/members`、`/sys/approvals`、`/sys/audit`、`/sys/security/events`、`/configs`、`/ai/runs`。
- 统一 envelope：成功 `{requestId,boundary,data}`（分页 `data:{items,total,page,pageSize}`）；错误 `{error:{code,message,details,fields},requestId,timestamp}`。错误码：`VALIDATION_FAILED` 422、`UNAUTHENTICATED` 401、`FORBIDDEN` 403、`NOT_FOUND` 404、`CONFLICT` 409、`PAYLOAD_TOO_LARGE` 413、`RATE_LIMITED` 429、`AI_DEGRADED` 200 内 `degraded=true`（AI 调用本身不阻断规则）、`INTERNAL` 500。所有写接口幂等/防重复（客户端 `Idempotency-Key` 可选；重复模型 ID 409）。角色由 `X-MoMA-Role`（`platform_admin|ops|developer|guest`）传递，演示模式默认 platform_admin；真实调用密钥场景仍需 `Authorization` 令牌，密钥停用/无效 403。

## 4. AI 调用链（安全、校验、降级、留痕）

1. 前端调用后端（`/models/{id}/trial`、`/routing/preview`、`/models/{id}/probe`），后端统一生成 `requestId`、校验角色/输入（长度、参数范围、提示注入边界），不接触浏览器侧 Key。
2. 后端以服务间地址 `MOMA_AI_BASE_URL`（默认 `http://ai:18151`；sandbox `127.0.0.1:28070`）调用 FastAPI，超时推理 30s/探测 30s；重试仅对可重试网络错误 1 次，不重试 4xx。
3. FastAPI 读取 env `MOMA_LLM_BASE_URL`（默认 OpenAI 兼容地址）、`MOMA_LLM_API_KEY`、`MOMA_LLM_MODEL`（默认 `deepseek-v4.1-flash`）；用 httpx 真实 POST `/chat/completions`（`stream=false`；如支持 SSE 则透传真实 chunk，禁止伪造）。
4. 请求模型：试用带 `messages[]` 多轮、`temperature`、`max_tokens`；路由预演由后端先产 `ruleCandidates`（规则：关键词/意图配置/模型状态/供应商过滤/策略评分），AI 请求含候选 JSON，返回严格 JSON（intent/confidence/l1Type/candidates/recommended/reason）；探测发最小真实 chat 请求并计时（TTFT=首字节/首包，latency=总耗时）。
5. 响应归一：`{status, degraded, degradedReason, needsReview:true, boundary, modelRequested, modelReturned, latencyMs, usage{promptTokens,completionTokens,totalTokens}, ...}`。无 Key、超时、非 2xx、JSON 解析失败、字段缺失/越界、空回复均 `degraded=true`（HTTP 200，不伪造 reply/结果）；探测失败 `available=false` 并保留原因。
6. 后端写 `ai_runs`（截断输入/输出摘要，不含 Key/Authorization）；写 `audit_events`（操作者/模块/结果）。AI 建议只展示，不自动保存路由/配置；任何 UI 显示 `needsReview=true` 与模型/耗时/token/状态/降级/边界。
7. 日志脱敏：仅记录 `requestId`、模型名、耗时、token、状态、错误码；配置加载时对 `MOMA_LLM_API_KEY` 做脱敏处理。

## 5. 规则与 AI 分层 / 路由流程

- **规则层（确定性）**：模型状态/供应商启停/ZDR/黑白名单/强制白名单硬约束 → 意图规则命中 → 候选能力/模型集合 → 策略评分（均衡=score*0.65 + 延迟分*0.35；成本优先=低价/低分惩罚；效果优先=score；供应商排序延迟/价格/吞吐/平衡；价格平方反比权重）→ 兜底模型。无可用供应商返回明确原因（不静默降级）。
- **AI 层**：意图分类/置信度/路由解释（输入用户请求+候选+偏好+可用状态）；不得覆盖硬约束（结果中 AI 推荐不在候选集时后端拒绝并标 `needsReview`/降级）；不得执行外部 MCP/A2A/供应商调用，只输出解释与建议。
- **探测层**：真实探测结果写 `probes`（source=active）；失败连续 3 次触发告警；种子指标仅用于演示展示，页面/API 明确 `source=demo` 或 `demoData`，不得写入 active 探测结果。
- **模型试用**：模型 ID 必须为公开上线（灰度模型仅测试角色/授权应用可试用；访客仅浏览不可试用）；真实调用模型名固定取 env，不按模型 ID 切换供应商（页面展示“演示模型映射至真实 DeepSeek-V4.1-Flash”边界）。

## 6. 角色/权限与安全边界

- RBAC 矩阵在 `role_permissions`，后端中间件按 `X-MoMA-Role` + 资源归属校验；写接口默认 `operate` 起，上下架/审批/组织/风控 `operate_ops/manage`；访客仅公开 GET；越权 403 + `audit_events(security=true)`，不返回数据。
- 密钥：`MOMA_LLM_API_KEY` 仅 AI 进程环境读取，后端不持久化、不转发给前端；MCP/A2A/供应商凭据仅存加密/掩码并只展示一次；调用密钥存 hash + 加密 secret，创建/轮换仅响应一次完整值；Authorization 令牌 HMAC（`keyId.exp.nonce.signature`）防重放，快速校验；日志/DB/响应扫描不得出现真实 Key/DSN/Authorization 明文（gate 验证）。
- 内容安全：输入长度限制、Prompt 越权指令不作为系统指令执行；输出文本仅以文本节点渲染（Svelte 禁 `{@html}`）；敏感/错误提示给原因+requestId。
- 外部端点：默认 `MOMA_ALLOW_EXTERNAL=false`，MCP/A2A/供应商仅为登记与演示；连通/试调用/握手由后端返回模拟的“演示端点不可达/已登记”说明或受控探测（不允许真实外网调用）；页面明确“演示注册信息”。

## 7. 部署与运行

- `deploy/docker-compose.yml`：`mysql`（8.x，库 `moma`，utf8mb4，或外接 personnel-mysql）、`backend`（18150，`MOMA_ADDR=:18150`，`MOMA_DB_DSN`、`MOMA_AI_BASE_URL=http://ai:18151`）、`ai`（18151，env Key/Base/Model）、`nginx`（30007，`/moma/` 静态 + `/moma/api/` 反代 backend）。沙箱 gate 使用 28066/28070，SQLite。
- 启动顺序：DB 健康→backend 自动 migrate→`scripts/seed-demo.sh` 灌种（幂等，仅空库）→AI 健康→nginx；`scripts/deploy-server.sh` 执行 compose/build/健康检查；`scripts/healthcheck.sh` 校验 `/moma/`、`/moma/api/v1/health`、AI `/health`、DB/种子。
- 回滚：镜像/前端静态保留上一版本；DB 迁移只增不删；配置变更写审计。
- 打包：`scripts/package.sh` 产出 `dist/moma-open-platform.tar.gz`（源码+构建产物，排除 node_modules/.venv/evidence/日志/真实 env）；`scripts/publish.sh` 构建并发布到部署目录（需 `MOMA_PUBLISH_CONFIRM=1`，不提交证据）。
- 日志：JSON 行结构化（requestId/actor/role/module/status/latency），不打印 Authorization/Key/DSN；错误含 requestId 便于检索。

## 8. 种子来源与演示数据边界

- `data/seed/manifest.json`：`demoData=true`、`dataBaseline=演示数据 · 2026-12`、来源原型、boundaries `演示数据|真实模型推理|需人工复核`；文件含 `models.json`（9）、`suppliers.json`（4）、`api_keys.json`（3 脱敏）、`intents.json`（4）、`mcp_tools.json`（4）、`a2a_agents.json`（5）、`a2a_tasks.json`（4）、`roles.json`（4）及本次按原型真实内容补充的 `orgs.json`、`users.json`、`permissions.json`、`mcp_templates.json`、`mcp_credentials.json`、`conversion_rules.json`、`rate_limit_policies.json`、`probe_schedules.json`、`approvals.json`、`audits.json`，全部标注 `demoData=true`（文件级字段或 manifest 声明），**不修改既有口径、不捏造指标、不存任何真实密钥**。
- 真实调用边界：`ai_runs`、`probes(source=active)`、`model_trial` 响应为真实 DeepSeek 调用结果；其余模型指标/日志/统计/端点/AgentCard/工具技能为演示种子或登记信息；页面在 AI 卡片展示实际模型与“真实模型推理/需人工复核”，在种子数据区展示“演示数据 · 2026-12”。

## 9. 关键算法/约束摘要（实现可直接落地）

- 四维评估：`total = round(tech*0.3 + effect*0.3 + safety*0.2 + stability*0.2)`；A≥90、B≥80、C<80；准入结论：total≥85 通过，70–84 待改进，<70 不通过；任一维度<60 触发下架评审。阈值可配置于 `system_configs`。
- 限流：RPM/TPM 双维度独立计数（按分钟窗口），任一超限 429 + `Retry-After`；特殊策略优先；L1–L6 六档；批量任务不走实时限流。计数存储可内存/DB（实现可替换，测试需可验证）。
- 批量：单文件≤100MB、每行合法 JSON、≤50000 行；超限 413（大小）/422（行数/格式）；状态机与进度落库；结果列出失败行号与原因。
- 编排：必须恰有入口 HTTP 节点为起点；无环；无孤立节点（每个节点可达且出度为 1 或终点）；保存前校验返回字段级错误。
- 密钥：`sk-moma-<random>` 全文仅在创建/轮换响应出现一次；列表/详情 `sk-****<last4>`；`key_hash=HMAC-SHA256(pepper, key)`；动态令牌 `Bearer <keyId>:<expEpoch>:<hmacHex>`，`hmac=HMAC-SHA256(signingSecret, keyId|exp)`，支持 300s 默认有效期；签名密钥不落明文。
- 审计：所有写操作 + 密钥/角色/审批/上下架/部署/告警处置/越权记录 `audit_events`，包含操作者角色、模块、动作、内容、结果、requestId。
