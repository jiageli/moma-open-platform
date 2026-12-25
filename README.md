# MoMA 开放平台

多模型与智能体聚合及服务引擎（MoMA），覆盖「行业应用引擎工具链」「推理服务标准工具链」与系统管理。仓库以两份 PRD 与可交互原型为功能真源，以能源设计系统 V1.8.4 为 UI 规范；spec 节点已冻结 `requirement.md`、`design.md`、`openapi.yaml`、`docs/ui-spec.md`、`delivery.yaml`，后续 backend/frontend/ai/test 按契约实现与验收。

## 功能真源（必须严格遵循）

- `docs/requirement/source/推理服务标准工具链需求规格说明书.txt` / `.docx`
- `docs/requirement/source/行业应用引擎工具链需求规格说明书.txt` / `.docx`
- `docs/prototypes/MoMA开放平台_原型.html`（`docs/prototypes/index.html` 为同一原型入口）
- `docs/requirement/overview.md`（范围、边界与验收原则）
- `docs/ui-spec.md`（V1.8.4 产品落地规约）
- `docs/design-system/`（能源设计系统 V1.8.4）

## 冻结契约（spec 产物）

| 文件 | 内容 |
|---|---|
| `requirement.md` | 范围/非目标、角色权限矩阵、20 个业务场景（含 AI 超时/无 Key/非法输出/越权/重复模型/密钥停用/端点不可用/审批驳回/批量超限/探测失败/重启持久/四态）、状态机、A-01–A-24 验收矩阵、AI 验收、不可接受项 |
| `design.md` | 架构、数据表、API 边界、AI 调用链、规则与 AI 分层、安全、部署、端口/库/env、种子/演示/真实边界 |
| `openapi.yaml` | OpenAPI 3.1 冻结接口（87 路径 / 111 操作），含请求/响应/错误/示例 |
| `docs/ui-spec.md` | V1.8.4 token/产品壳/路由/页面/四态/响应式/AI 交互/testid/前门禁 |
| `docs/architecture.md` / `docs/runbook.md` / `docs/README.md` | 架构、运行/部署/故障、文档索引 |
| `delivery.yaml` | 交付契约：key/路径/端口/命令/数据库/AI 边界/requiredPaths |
| `scripts/contract.py` `ci.sh` `gate.sh` `seed-demo.sh` `publish.sh` `deploy-server.sh` `package.sh` `healthcheck.sh` | 契约校验、严格门禁、种子、发布/部署/打包/健康检查 |

## 产品范围

平台首页、行业应用引擎工具链（生态汇聚、MCP资源与工具接入、MCP服务构建与部署、MCP运行监控与治理、A2A协议与协同机制、模型实时感知）、推理服务标准工具链（统一推理服务、API鉴权与调用、调用多模型与服务集成）、系统管理（角色/权限、组织、运营、审计）。11 个业务模块 / 12 条主路由（`/`、`/ecology`、`/mcp-access`、`/mcp-service`、`/mcp-govern`、`/a2a`、`/sense`、`/infer`、`/uni-infer`、`/api-auth`、`/multi-model`、`/sysmgmt`）+ 12 条原型子页路由可达。

## 技术栈基线

- 后端：Go 1.23 + Gin + GORM；生产 MySQL 8（库 `moma`，共享 personnel-mysql），测试 SQLite。
- 前端：Svelte 5 + TypeScript + Vite；base `/moma/`；标准产品壳 + 左侧模块树/页内标签。
- AI：Python 3.11 FastAPI + httpx；真实调用 DeepSeek-V4.1-Flash（OpenAI 兼容网关）；无 Key/超时/解析失败诚实降级；三类真实能力：模型在线试用、意图识别与路由预演、模型探测。
- 端口：产品后端 `18150`、AI `18151`；sandbox gate 后端 `28066`、AI `28070`；30007 平台路由 `/moma/`；API `/moma/api/v1`。
- API：无登录演示模式（`X-MoMA-Role`）；角色切换在顶栏/页面内即时生效（菜单可见范围与按钮只读/可操作）；越权 403+审计。

## 关键边界

- 原型中的模型清单、供应商、日志、统计数值为演示数据；`data/seed/` 保留来源与 `demoData` 标识（含原型补充 `prototype-extra.json`，不改既有口径）。
- 模型在线试用、意图识别/路由预演、模型探测必须真实调用 DeepSeek-V4.1-Flash；不得用静态文案、规则桩或 mock 冒充模型调用；AI 结果展示模型/耗时/token/状态/降级/需人工复核（`needsReview=true`）。
- 不接真实第三方模型/供应商计费/支付/发票；不包含模型训练；外部 MCP/A2A 端点仅作为演示注册信息，默认不真实外网调用。
- 不出现内部 LoopForge/流水线研发语言；MCP/A2A/Agent/智能体是业务术语，按 PRD 使用。
- 密钥只从环境变量读取（`MOMA_LLM_API_KEY` / `MOMA_LLM_BASE_URL` / `MOMA_LLM_MODEL`），不入库/日志/响应/前端 bundle；调用密钥创建后仅完整展示一次、列表脱敏、停用不可逆。

## 快速命令

```bash
python3 scripts/contract.py check
bash scripts/seed-demo.sh --check
bash scripts/ci.sh
MOMA_LLM_API_KEY=... bash scripts/gate.sh   # 缺 Key 直接失败
bash scripts/deploy-server.sh && bash scripts/healthcheck.sh
```

详见 `docs/README.md`、`docs/runbook.md`、`requirement.md`、`design.md`、`openapi.yaml`、`docs/ui-spec.md`。
