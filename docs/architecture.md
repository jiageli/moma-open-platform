# MoMA 开放平台 · 架构说明

> 详细设计/数据表/算法见根目录 `design.md`；接口契约见 `openapi.yaml`；验收见 `requirement.md`；UI 见 `docs/ui-spec.md`。

## 1. 组件与端口

| 组件 | 技术 | 端口/路径 | 说明 |
|---|---|---|---|
| 前端 SPA | Svelte 5 + TS + Vite | 30007 `/moma/` | base `/moma/`；history 路由；V1.8.4 产品壳；API 走 `/moma/api/v1` |
| 后端 API | Go 1.23 + Gin + GORM | 18150（`MOMA_ADDR=:18150`） | 产品 API；sandbox gate `28066`；RBAC/状态机/密钥/限流/审计 |
| AI 服务 | Python 3.11 + FastAPI + httpx | 18151（`MOMA_AI_ADDR=:18151`） | 真实调用 DeepSeek-V4.1-Flash；sandbox `28070` |
| 数据库 | MySQL 8（库 `moma`） | personnel-mysql | 测试用 SQLite（`MOMA_DB_DSN`） |
| 网关 | nginx | 30007 | `/moma/` 静态 + `/moma/api/` 反代后端；AI 不对外直连 |

## 2. 逻辑架构

```
Browser ── /moma/ ── SPA（Header + 模块树 + 页内标签 + 四态）
   │  /moma/api/v1  {requestId,boundary,data} / {error,requestId,timestamp}
   ▼
nginx :30007 ── backend :18150 (Gin)
                   ├─ RequestID / Role / RBAC / Audit middleware
                   ├─ 规则层：模型/供应商/密钥/路由/限流/批量/编排/状态机
                   ├─ 持久化：MySQL 8 moma（SQLite 测试）
                   └─ AI client ─→ ai :18151 (FastAPI) ── OpenAI 兼容网关
                                     ├─ /moma-ai/api/v1/model-trial
                                     ├─ /moma-ai/api/v1/intent-route
                                     └─ /moma-ai/api/v1/model-probe
```

**边界**：规则是确定性主链路；AI 提供语义分类/解释/试用/探测，不自动改配置、不伪造结果、不阻塞规则，所有 AI 结果 `needsReview=true`。演示种子与真实模型调用分离：种子模型指标/日志/统计/外部端点仅展示；AI 三类与探测 `source=active` 为真实推理。

**无登录演示模式**：角色经 `X-MoMA-Role`（`platform_admin|ops|developer|guest`）传递，默认 `platform_admin`；写接口后端按 `role_permissions` 与资源归属校验，越权 403+安全审计。密钥只从环境变量读取（`MOMA_LLM_API_KEY` / `MOMA_LLM_BASE_URL` / `MOMA_LLM_MODEL`）；调用密钥/凭据仅一次完整展示、库中存 hash/加密或掩码。

## 3. 数据与模块映射

- 生态汇聚：`models`、`model_versions`、`model_evaluations`、`admission_flows/steps`、`suppliers`、`supplier_batches`、`api_keys`、`key_token_history`、`route_preferences`、`intents`、`usage_stats`、`call_logs`。
- MCP：`mcp_tools`、`mcp_resources`、`mcp_templates`、`mcp_servers`、`mcp_deployments`、`mcp_alerts`、`mcp_credentials`、`mcp_route_policies`、`conversion_rules`。
- A2A：`a2a_agents`、`a2a_tasks`；`probes`、`ai_runs`、`rate_limit_policies/hits`、`system_configs`。
- 推理/鉴权/多模型：`batch_tasks`、`orchestrations`，模型/供应商/密钥共用。
- 系统：`orgs`、`users`、`roles`、`role_permissions`、`approvals`、`audit_events`。
- 完整字段/约束见 `design.md` §2。

## 4. 部署拓扑

生产：`deploy/docker-compose.yml` 启动 mysql、backend、ai、nginx；`deploy/nginx.conf` 暴露 30007，`/moma/` 静态、`/moma/api/` 反代。环境变量仅通过 `deploy/.env`/平台注入，示例文件只含占位符（`deploy/.env.example`）。沙箱 gate 使用 28066（后端）/28070（AI）+ SQLite，不依赖生产 MySQL；测试注入 `MOMA_LLM_API_KEY` 必须真实调用三类 AI，缺 Key 必须失败。

启动：DB 健康 → backend migrate → `scripts/seed-demo.sh`（空库幂等灌种）→ ai 启动 → nginx → `scripts/healthcheck.sh`。重启后数据持久（MySQL/测试 SQLite 文件）；`/health` 聚合 DB/AI 状态，`/meta` 暴露边界与 AI 配置状态（不泄露 Key）。
