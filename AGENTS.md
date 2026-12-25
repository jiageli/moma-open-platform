# 团队约束（MoMA 开放平台）

1. 先读：`docs/requirement/source/` 两份 PRD、`docs/prototypes/index.html`、`docs/requirement/overview.md`、`docs/ui-spec.md`、`docs/design-system/`、`data/seed/`、`delivery.yaml`。
2. 功能严格对齐 PRD 与原型：平台首页 + 行业应用引擎工具链 6 模块 + 推理服务标准工具链 3 模块 + 系统管理；原型页面/标签中的卡片、表格、表单、步骤、筛选、抽屉/弹窗必须可操作或明确禁用原因。
3. UI 遵循 V1.8.4：统一 Header/侧栏/产品壳、正文 14/22、卡片圆角 8、间距 16/12、按钮主次、自定义 Select/InputNumber、表格、四态、抽屉/弹窗可 ESC/遮罩关闭、滚动最后内容可见；原型配色/HUD 不照搬。
4. 去内部研发语言：不出现 LoopForge/流水线/Stage 1/阶段一等内部词；MCP/A2A/Agent/智能体/模型是业务术语，按 PRD 正常使用。
5. AI 必须真实：在线试用、意图识别/路由预演、模型探测真实调用 `DeepSeek-V4.1-Flash`，展示模型/耗时/token/状态/降级/需复核；缺 Key/超时/非法输出诚实降级，不得伪造调用或结果。
6. 真实全栈：所有页面数据来自后端 API 并持久化；写操作有校验、错误反馈与防重复；角色切换真实影响菜单/按钮/数据范围；禁止前端硬编码假数据覆盖后端。
7. 安全与边界：不提交密钥/DSN/Authorization；密钥只从环境变量读取；不实现真实第三方模型/计费/支付/发票；演示数据与真实模型调用边界在页面/API 标注。
8. 测试/证据：gate 不得削弱、跳过真实 AI 或伪造证据；不得修改种子迎合 gate；业务改动先提交，证据提交只含报告/证据。
