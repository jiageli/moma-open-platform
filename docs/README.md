# MoMA 开放平台 · 文档索引

> 功能真源：`requirement/source/` 两份 PRD 与 `prototypes/` 可交互原型；冻结契约：根目录 `requirement.md`、`design.md`、`openapi.yaml`、`delivery.yaml`，以及本目录 `ui-spec.md`。UI 规范：`design-system/`（能源设计系统 V1.8.4）。

| 文档 | 用途 |
|---|---|
| `../requirement.md` | 范围/非目标、角色权限矩阵、20 个业务场景（含异常）、状态机、A-01–A-24 验收矩阵、AI 验收、不可接受项 |
| `../design.md` | 总体架构、数据表（models/suppliers/api_keys/intents/mcp_*/a2a_*/ai_runs/audit_events/orgs/users/roles/usage_stats 等）、API 边界、AI 调用链、规则与 AI 分层、安全边界、端口/库/env、种子与演示边界 |
| `../openapi.yaml` | OpenAPI 3.1 冻结接口（111 个操作 / 87 路径）：首页、模型/供应商/密钥/意图/工具/智能体/任务/组织/角色/审计/配置 CRUD、模型注册/评估/准入/上下架、密钥/令牌/限流、路由偏好/预演、在线试用、意图路由、模型探测、MCP/A2A/批量推理/编排、健康/元信息、错误体与示例 |
| `ui-spec.md` | V1.8.4 落地规约：token、Header/模块树/页内标签、四态、响应式、AI 交互、角色切换、testid、前门禁 |
| `architecture.md` | 组件/端口/数据映射/部署拓扑 |
| `runbook.md` | 环境变量、本地开发、门禁、生产部署、打包发布、故障处置 |
| `requirement/overview.md` | 产品总览与强制原则（V1 冻结同步） |
| `requirement/source/推理服务标准工具链需求规格说明书.txt` | PRD：首页、统一推理、API 鉴权、多模型集成、系统管理 |
| `requirement/source/行业应用引擎工具链需求规格说明书.txt` | PRD：生态汇聚、MCP 接入/构建/治理、A2A、模型实时感知 |
| `prototypes/MoMA开放平台_原型.html` / `prototypes/index.html` | 可交互原型（业务页面/标签/字段/流程基线） |
| `prototypes/README.md` | 原型说明与产品化替换边界 |
| `design-system/` | 能源设计系统 V1.8.4（README、components、tokens.json、loopforge-spec.yaml） |

## 交付命令

```bash
python3 scripts/contract.py check
bash scripts/seed-demo.sh --check
bash scripts/ci.sh
MOMA_LLM_API_KEY=... bash scripts/gate.sh
bash scripts/deploy-server.sh && bash scripts/healthcheck.sh
```

## 关键约束速览

- 30007 `/moma/`；API `/moma/api/v1`；后端 18150、AI 18151；sandbox gate 28066/28070；MySQL 库 `moma`（测试 SQLite）。
- 11 模块 / 12 主路由 + 12 原型子页可达；四角色切换即时生效；无登录演示模式。
- 真实 AI 三类（模型在线试用/意图路由预演/模型探测）必须真实调用 DeepSeek-V4.1-Flash；缺 Key/超时/非法输出诚实降级，不阻塞规则；所有 AI 结果 `needsReview=true`；密钥不入库/日志/响应。
- 演示数据（`data/seed/`，`demoData=true`）与真实模型推理边界在页面/API 标注；不接真实第三方计费/支付/发票/外网 MCP/A2A。
- 去内部研发词（LoopForge/流水线/Stage 1/阶段一/STEP 1-5）；MCP/A2A/Agent/智能体为业务词。
