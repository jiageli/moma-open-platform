# MoMA 原型基线说明

- `index.html` / `MoMA开放平台_原型.html`：来自 `/data/lixiangjia/dsh/loopforge-proj/计收/应用工具链原型设计.html` 的可交互设计原型。
- 原型包含 4 个平台级导航：平台首页、行业应用引擎工具链（6 模块）、推理服务标准工具链（3 模块）、系统管理；页内多标签与子页（protocol/mcp/mcp-resource/mcp-template/mcp-deploy/mcp-monitor/mcp-scale/mcp-secgroup/mcp-auth/mcp-lb/mcp-adapt/proto-synergy）均按原型与 PRD 实现，可直达或作为模块页内标签/子页，刷新可达。
- 原型里的静态数据用于演示种子；`data/seed/` 已抽取 models/suppliers/api_keys/intents/mcp_tools/a2a_agents/a2a_tasks/roles，并基于原型真实页面内容补充 `prototype-extra.json`（组织/成员/权限矩阵/模板/凭据/转换规则/限流/探测调度/审批/审计/编排/部署/告警/路由偏好/关键配置，`demoData=true`）。既有种子口径不改，不捏造指标、不存真实密钥。
- 所有静态 toast/模拟动作在产品中必须由真实后端 API/数据库/模型调用实现；外部第三方 MCP/A2A/模型只登记为演示信息，不发起真实外网调用。模型在线试用、意图识别与路由预演、模型探测必须真实调用 DeepSeek-V4.1-Flash，不得用原型静态回复或种子指标冒充。
- 原型中的 `simulateRoute`、`runIntent`、`pgSend` 静态文案与本地随机数仅作交互示意；实现必须替换为真实 API/AI 调用（模型/耗时/token/状态/降级/需人工复核可见），失败诚实降级。
- 原型业务阶段（模型注册七环节、准入六步、部署五步）可作为业务说明展示，但不得出现内部 LoopForge/流水线/Stage 1/阶段一/STEP 1-5 词，不得做成强制向导。
- UI 外壳、组件、颜色、响应式以 `docs/design-system` V1.8.4 与 `docs/ui-spec.md` 为准，不照搬原型的配色/HUD；原型页面/字段/标签/业务内容以 PRD 与原型为准。
- 原型与 PRD 冲突：功能验收以 PRD 为准，页面内容/标签/业务字段以原型为基线，UI 以 V1.8.4 为准。
