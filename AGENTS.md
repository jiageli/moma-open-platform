# 团队约束（MoMA 开放平台）

1. 先读：`docs/requirement/source/` 两份 PRD、`docs/prototypes/index.html`、`docs/requirement/overview.md`、`docs/ui-spec.md`、`docs/design-system/`、`data/seed/`、`delivery.yaml`；冻结契约：`requirement.md`、`design.md`、`openapi.yaml`、`docs/ui-spec.md`、`delivery.yaml`（本文件位于仓库；交付流水线另有根目录副本，内容一致）。
2. 功能严格对齐 PRD 与原型：平台首页 + 行业应用引擎工具链 6 模块 + 推理服务标准工具链 3 模块 + 系统管理；11 模块 / 12 主路由 + 原型 12 子页可达；原型页面/标签中的卡片、表格、表单、步骤、筛选、抽屉/弹窗必须可操作或明确禁用原因；接口按 `openapi.yaml`，不可擅自改字段/路径/状态码（变更需 spec 评审并同步契约）。
3. UI 遵循 V1.8.4：统一 Header/侧栏/产品壳、正文 14/22、卡片圆角 8、间距 16/12、按钮主次顺序、自定义 Select/InputNumber（`[−][右对齐数值][单位][＋]`、隐藏原生 spinner）、表格局部滚动、四态、抽屉/弹窗 ESC/遮罩可关、滚动最后内容可见；原型配色/HUD 不照搬；Logo 桌面 36/窄屏 32、radius 8；无 `border-image` 破圆角。
4. 去内部研发语言：不出现 LoopForge/流水线/Stage 1/阶段一/STEP 1-5 等内部词；MCP/A2A/Agent/智能体/模型是业务术语，按 PRD 正常使用；不出现 `{@html}`/mock/stub/TODO/待实现/待开发/非真实模型。
5. AI 必须真实：模型在线试用、意图识别/路由预演、模型探测真实调用 `DeepSeek-V4.1-Flash`（env `MOMA_LLM_API_KEY`、`MOMA_LLM_BASE_URL`、`MOMA_LLM_MODEL`），展示实际模型/耗时/token/状态/降级/需人工复核；缺 Key/超时/非法输出诚实降级，不得伪造调用或结果；规则候选不阻塞；写 `ai_runs`；所有 AI 结果 `needsReview=true`；AI 不自动改配置。
6. 真实全栈：所有页面数据来自后端 API 并持久化；写操作有校验、错误反馈与防重复；角色切换真实影响菜单/按钮/数据范围（后端 RBAC 越权 403+安全审计）；禁止前端硬编码假数据覆盖后端。
7. 安全与边界：不提交密钥/DSN/Authorization/真实 `.env`；密钥只从环境变量读取；密钥创建/轮换仅完整展示一次、列表脱敏、停用不可逆；不实现真实第三方模型/计费/支付/发票/外网 MCP/A2A 调用；演示数据与真实模型调用边界在页面/API 标注（`boundary`）。
8. 测试/证据：`scripts/gate.sh` 不得削弱、跳过真实 AI 或伪造证据；必须注入 `MOMA_LLM_API_KEY` 真实验证三类 AI，另测无 Key 降级；不得修改种子迎合 gate；gate 失败即非零，不得 `|| true`；业务改动先提交，证据提交只含报告/证据（`evidence/`/`test-report/` 不入产品仓库）。
9. 数据/种子：`data/seed/` 为演示数据源（`demoData=true`），既有口径不改；如需补充必须来自原型真实内容并标注 demoData（当前补充在 `prototype-extra.json`）。
10. 端口/库：产品后端 18150、AI 18151；sandbox gate 28066/28070；30007 `/moma/`；API `/moma/api/v1`；MySQL 库 `moma`（测试 SQLite）；无登录演示模式。
