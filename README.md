# MoMA 开放平台

多模型与智能体聚合及服务引擎（MoMA），覆盖「行业应用引擎工具链」「推理服务标准工具链」与系统管理。仓库以两份 PRD 与可交互原型为功能真源，以能源设计系统 V1.8.4 为 UI 规范。

## 功能真源（必须严格遵循）

- `docs/requirement/source/推理服务标准工具链需求规格说明书.txt` / `.docx`
- `docs/requirement/source/行业应用引擎工具链需求规格说明书.txt` / `.docx`
- `docs/prototypes/MoMA开放平台_原型.html`（`docs/prototypes/index.html` 为同一原型入口）
- `docs/requirement/overview.md`（范围、边界与验收原则）
- `docs/ui-spec.md`（V1.8.4 产品落地规约）
- `docs/design-system/`（能源设计系统 V1.8.4）

## 产品范围

平台首页、行业应用引擎工具链（生态汇聚、MCP资源与工具接入、MCP服务构建与部署、MCP运行监控与治理、A2A协议与协同机制、模型实时感知）、推理服务标准工具链（统一推理服务、API鉴权与调用、调用多模型与服务集成）、系统管理（角色/权限、组织、运营、审计）。

## 技术栈基线

- 后端：Go 1.23 + Gin + GORM；生产 MySQL 8（库 `moma`），测试 SQLite。
- 前端：Svelte 5 + TypeScript + Vite；base `/moma/`；标准产品壳 + 左侧模块树/页内标签。
- AI：Python 3.11 FastAPI + httpx；真实调用 DeepSeek-V4.1-Flash（OpenAI 兼容网关）；无 Key/超时/解析失败诚实降级。
- 端口：产品后端 `18150`、AI `18151`；sandbox gate 后端 `28066`、AI `28070`；30007 平台路由 `/moma/`。
- API：`/moma/api/v1`；无登录演示模式；角色切换在顶栏/页面内即时生效（菜单可见范围与按钮只读/可操作）。

## 关键边界

- 原型中的模型清单、供应商、日志、统计数值为演示数据；`data/seed/` 保留来源与 `demoData` 标识。
- 模型在线试用、意图识别/路由预演、模型探测必须真实调用 DeepSeek-V4.1-Flash；不得用静态文案、规则桩或 mock 冒充模型调用。
- 不接真实第三方模型/供应商计费/支付/发票；不包含模型训练；外部 MCP/A2A 端点仅作为演示注册信息，不做真实外网调用。
- 不出现内部 LoopForge/流水线研发语言；MCP/A2A/Agent/智能体是业务术语，按 PRD 使用。
