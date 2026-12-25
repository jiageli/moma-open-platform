# MoMA 原型基线说明

- `index.html` / `MoMA开放平台_原型.html`：来自 `/data/lixiangjia/dsh/loopforge-proj/计收/应用工具链原型设计.html` 的可交互设计原型。
- 原型包含 4 个平台级导航：平台首页、行业应用引擎工具链（6 模块）、推理服务标准工具链（3 模块）、系统管理；页内多标签与子页（protocol/mcp/mcp-resource/mcp-template/mcp-deploy/mcp-monitor/mcp-scale/mcp-secgroup/mcp-auth/mcp-lb/mcp-adapt/proto-synergy）均按原型与 PRD 实现。
- 原型里的静态数据用于演示种子；`data/seed/` 已抽取 models/suppliers/api_keys/intents/mcp_tools/a2a_agents/a2a_tasks/roles。
- 所有静态 toast/模拟动作在产品中必须由真实后端 API/数据库/模型调用实现；外部第三方 MCP/A2A/模型只登记为演示信息，不发起真实外网调用。
- UI 外壳、组件、颜色、响应式以 `docs/design-system` V1.8.4 与 `docs/ui-spec.md` 为准，不照搬原型的配色/HUD。
