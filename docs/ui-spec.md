# MoMA 开放平台 · UI 落地规约（V1.8.4 冻结版）

> 适用 `/moma/` SPA（Svelte 5 + TS + Vite）。本文件冻结 MoMA 的页面壳、交互、AI 与验收口径；必须同时遵循 `docs/design-system/` 能源设计系统 V1.8.4。原型只提供业务内容/字段/业务阶段，不提供最终视觉外壳与配色。接口与数据契约见 `openapi.yaml` / `design.md`，验收见 `requirement.md`。

## 1. Token 层（必须落地为 CSS 变量）

文件 `frontend/src/styles/tokens.css` 必须定义并全站引用：
- 颜色：`--color-primary-100 #E6F1FF`、`--color-primary-200 #BAD8FF`、`--color-primary-300 #91BDFF`、`--color-primary-400 #69A0FF`、`--color-primary-500 #407FFF`、`--color-primary-600 #165DFF`、`--color-primary-700 #0940D9`；`--color-success #00B42A`、`--color-error #F53F3F`、`--color-warning #FF7D00`、`--color-link #165DFF`；`--color-bg-container #FFFFFF`、`--color-bg-light #F1F3F6`、`--color-bg-surface #F7F8FA`、`--color-bg-page #F2F4F9`。
- 文字：`--color-text-primary #000000`、`--color-text-secondary #4F5765`、`--color-text-tertiary #5A6270`、`--color-text-placeholder #6F7683`、`--color-text-disabled #B0B6C0`。说明/辅助文字必须 tertiary 或更深；正文对比度 ≥4.5:1；placeholder 不得当说明。
- 描边：`--color-border-default #E5E6EB`、`--color-border-strong #D4D5DE`、`--color-border-active #165DFF`；分割线 `--color-divider-muted #F1F3F6`、`--color-divider-emphasis #BAD8FF`。
- 字体：`--font-family-base: "MiSans","PingFang SC","Microsoft YaHei","Source Han Sans",sans-serif`；`--font-size-caption:12px`、`--font-size-body:14px`、`--font-size-body-lg:16px`、`--font-size-heading-sm:18px`、`--font-size-heading-md:20px`、`--font-size-heading-lg:24px`；`--line-height-body:22px`。
- 间距/圆角/阴影：`--spacing-4/8/12/16/18/24/32/40/48`；`--radius-sm:4px`、`--radius-md:6px`、`--radius-lg:8px`、`--radius-xl:12px`；`--shadow-elevation-1/2/3`；`--input-height:40px`、`--input-height-sm:32px`。
- AI 渐变：`--color-gradient-ai: linear-gradient(90deg,#FF6B3D 0%,#BD9AFF 16%,#FFC285 46%,#CBDBFF 75%,#6192FF 100%)`，仅用于 AI Composer 激活态描边/功能强调，不承载状态语义；AI 结果卡顶部不画渐变线。
- 布局：Header 56px；内容 `max-width:1320px`、padding 16–24px、底部 32px；卡片 gap 16（页面）/12（卡片组）；卡片 radius 8（大容器 12）；不使用 `border-image` 破坏圆角。

## 2. 字体/层级/组件（V1.8.4 强制）

- 导航/页面标题 24/32 600；区块标题 18/26 600；卡片标题 16/24 600；正文/表格/表单/状态/列表/弹窗正文 14/22 400；标签 12/20 500；说明 12/20 400。12px 不得用作正文。
- 按钮：高度 40（紧凑 32）、radius 6；同组主按钮实色在前（同屏/同模块最多 1 个），次按钮描边/浅色在后，文字按钮最后；loading 禁用并保持宽度稳定；纯图标按钮 `aria-label`。
- 输入：Input/Textarea/Select 自定义浮层（elevation.2，选中主色，键盘 ↑↓/Enter/Esc）；InputNumber 必须 `[−][右对齐数值 tabular-nums][单位][＋]`，边界禁用、键盘 ↑↓、隐藏原生 spinner、单位不叠压；标签左对齐；错误就近显示；数值字段单位在输入框后。
- 表格：自定义样式（表头浅底、1px 边框、行 hover/选中、状态 8px 点+文字、操作链接主色、操作以 1px 竖线分隔）；横向滚动固定在表容器内；空态保留表头+文案+下一步行动。
- 反馈：Toast 顶部居中 3s 单行；Alert 页内常驻可关闭；危险/不可逆操作 Dialog/Popconfirm 二次确认；Drawer 右 400（窄屏全宽）可 ESC/遮罩关闭；禁止隐藏关闭/禁 ESC；Loading 超 300ms 才展示。
- 卡片/滚动：卡片 radius 8、`overflow` 不截断内容；独立滚动区 `min-height:0; overflow-y:auto; overscroll-behavior:contain; padding-bottom:32px`；flex 滚动容器子项 `flex:0 0 auto`；禁止 `overflow:hidden` 截断最后内容；页面 body 与内部容器不得双滚动；表格/画布局部滚动；1440/1920/390 滚到底最后块完整可见。
- Logo：单一产品标识 SVG（`frontend/public/logo.svg`），桌面 36×36、窄屏 32×32、radius 8、与系统名垂直居中、间距 8px；不拉伸、不加描边/发光/阴影/渐变底。

## 3. 产品壳与路由（11 模块 / 12 条主路由 + 12 条原型子页可达）

- 全局 Header 56px：Logo + “MoMA 开放平台” + 副标题“多模型与智能体聚合及服务引擎” + 左侧模块树入口/移动菜单 + 右侧角色切换（`data-testid="role-select"`：平台管理员/运营人员/应用开发者/访客）、演示边界状态点、模型状态（已配置/降级）、用户占位。
- 左侧模块树（桌面 252px，小屏抽屉）：平台首页 `/`；行业应用引擎工具链（生态汇聚 `/ecology`、MCP资源与工具接入 `/mcp-access`、MCP服务构建与部署 `/mcp-service`、MCP运行监控与治理 `/mcp-govern`、A2A协议与协同机制 `/a2a`、模型实时感知 `/sense`）；推理服务标准工具链（统一推理服务 `/infer` 与 `/uni-infer`、API鉴权与调用 `/api-auth`、调用多模型与服务集成 `/multi-model`）；系统管理 `/sysmgmt`。当前节点高亮；角色切换后无权限节点隐藏/不可达；搜索节点可选。
- 路由 history base `/moma/`：上述主路由 + 原型子页 `/protocol`、`/mcp`、`/mcp-resource`、`/mcp-template`、`/mcp-deploy`、`/mcp-monitor`、`/mcp-scale`、`/mcp-secgroup`、`/mcp-auth`、`/mcp-lb`、`/mcp-adapt`、`/proto-synergy`，可直达或作为模块页内标签/子页（刷新直达不 404；无权限回首页/无权限态）。
- 全局页脚/状态条：`演示数据 · 2026-12 · 真实模型推理 · 需人工复核`（真实调用按页面/API 标注实际模型；不要把演示指标说成真实）。AI 卡片显示实际模型、耗时、token、状态、降级原因、需人工复核。
- 禁止内部研发词：`LoopForge`、`流水线`、`Stage 1`、`阶段一`、`STEP 1-5`（业务注册/准入/部署阶段用中文业务名称展示，可作为页面信息，不得做成强制向导）；MCP/A2A/Agent/智能体/模型是业务词，必须按 PRD 出现。禁止 `{@html}`、mock/stub/TODO/待实现/待开发/非真实模型。
- 页内标签标准 Tab 样式；标签切换保留筛选/页码状态（页面 query/local state）；Tab 内容可滚动不撑爆。

## 4. 模块页面（严格按原型页面与 PRD；接口见 openapi.yaml）

### 4.1 首页 `/`（`GET /home/summary`）
运行指标 4 卡（在架模型数/供应商数/调用成功率/活跃应用数，按角色数据范围）+ 工具链功能入口卡片（按角色可见）+ 调用趋势（7 日/30 日/1 年切换，折线/环形/排行）+ 模型服务广场推荐（`model-card`，状态标签、详情/在线试用；灰度不进公开目录，访客不显示试用按钮）+ 待办与告警（待审批/告警/即将下线，点击跳转）。四态；点击入口跳转。

### 4.2 生态汇聚 `/ecology`
页内标签：模型资源池建设、四维能力评估体系、准入机制、模型服务广场与 Token 运营、统一 API 接入能力、供应商快速接入。
- 模型资源池：七环节业务说明、模型清单筛选/搜索/分页/状态（`pool-table`）、注册模型（`register-model`/`register-submit`，真实校验、重复 ID 提示、提交新增）、模型详情抽屉/标签（基础信息&供应商/监控信息/代码示例/在线试用；`model-detail`）。
- 四维评估：雷达图/维度卡/评估记录/发起复评（人工原因必填；`eval-radar`）；低维阈值触发下架提示。
- 准入：六步流程与状态流转（灰度→公开上线→即将下线→下线），操作记录（人/时间/原因）、供应商纳管 CRUD（`supplier-wizard` 三步）。
- 模型服务广场 & Token 运营：筛选/排序/详情/在线试用（`model-plaza`）；调用密钥 CRUD/停用/启用（`key-list`/`key-create`/`key-disable`；完整仅展示一次、掩码、二次确认）；路由偏好设置（默认/兜底模型、均衡/成本/效果、供应商排序、ZDR/缓存/参数覆盖/蒸馏/内容安全/黑白名单/强制白名单）与保存；路由预演（`route-preview`，真实 AI）；使用统计（`token-table`、7 日/30 日/1 年、积分/Tokens/图像视频、趋势/占比/排行/明细/导出 `usage-export`）；运营看板/排行榜。
- 统一 API 接入能力：六类 API 卡片/示例（基础语言/多模态/密钥/会话/文件/场景），复制真实可用示例（不含真实 Key）。
- 供应商快速接入：三步向导（注册供应商→管理模型→注册与绑定模型）、模板配置、连通探测/试调用、批量提交/逐项结果/失败不影响其他项。
- 真实 AI：模型详情在线试用（`model-trial`/`trial-input`/`trial-send`/`trial-message`/`trial-meta`）；路由预演（`intent-input`/`intent-run`/`intent-result`）；其余真实落库。

### 4.3 MCP资源与工具接入 `/mcp-access`
标签：工具接入管理（`mcp-tools`/`mcp-add-tool`：列表/添加/URL/认证/技能/启停/状态/调用次数）、协议化资源接入（模型/智能体/工具三类）、基础资源配置与管理（计算/存储/网络指标、申请弹性扩容）、协议角色与会话调用（六步时间线、安全边界、调用日志、异常处理）。工具仅创建者可见；外部端点仅演示注册不真实外网调用，页面标注演示；添加后握手失败显示原因并可重试。

### 4.4 MCP服务构建与部署 `/mcp-service`
模板与定制（四场景模板/自定义模板/版本管理/回退）、部署与编排（五步流程、一键/批量部署进度、初始化、`mcp-deploy-list`）、扩展与升级（水平/垂直/灰度/回滚、实例规模、低峰执行提示）。资源校验不通过启动按钮禁用并提示缺失项。

### 4.5 MCP运行监控与治理 `/mcp-govern`
能力总览；监控·日志·告警（指标/趋势/日志检索/链路追溯/告警分级开关/处置回写、`mcp-monitor-log`）；认证·授权·凭据（`mcp-auth-table`、颁发/轮换/吊销、仅一次展示）；路由·均衡·缓存（`mcp-lb-config`、策略切换/缓存 TTL/负载分布/异常提示）；转换规则与在线验证（规则列表/新建/在线转换测试 `mcp-adapt-test`/丢失字段显式提示）。

### 4.6 A2A协议与协同机制 `/a2a`
协议体系总览；能力发现与智能体接入（按地址获取 AgentCard、版本校验、卡片/技能、添加 `a2a-add-agent`、不可用/刷新、`a2a-agent-card`）；任务管理与协作通信（`a2a-task-list`/`a2a-task-run`：状态 submitted/working/completed/failed/canceled、消息类型、消耗统计、异常处理）；协同架构与互操作（MCP/A2A 统一封装/版本管理/跨协议测试，结果明确演示边界）。

### 4.7 模型实时感知 `/sense`
标签：意图识别（二级分层路由架构、真实 AI 路由预演 `intent-input`/`intent-run`/`intent-result`、分类配置新增/编辑/启停）；模型探测（三维能力表征、探测任务调度表、真实探测 `probe-run`/`probe-result`、30秒/1小时/1天窗口）；效果监控；智能路由调度（偏好/权重/演练）；性能保障与故障转移（供应商角色/故障演练/切换记录）；数据隐私与安全合规（ZDR/蒸馏/内容审核/黑白名单/合规审计）；用户限流管理（六档策略/特殊策略/命中记录/预警）；服务架构支撑（控制面/数据面）；微服务功能规划与服务组件；微服务调用关系与关键配置。

### 4.8 统一推理服务 `/infer` & `/uni-infer`
`/infer` 为工具链总览入口（卡片跳转 `/uni-infer`/`/api-auth`/`/multi-model`/`/sysmgmt`）；`/uni-infer` 含标准化接口八环节、统一请求/响应（示例/复制）、多接口兼容、多模式支持与批量推理（`uni-infer-tabs`、`batch-task-list`/`batch-create`：列表/创建 jsonl 或示例/状态/结果/取消/进度/上限提示）。模型在线调试可调用真实模型；批量任务真实落库，不伪造执行结果。超限提示 100MB/5 万条。

### 4.9 API鉴权与调用 `/api-auth`
三层密钥体系说明与列表/配置/停用；动态时效令牌（`token-generate`：密钥 ID/签名密钥/有效秒数/生成 Authorization/复制/倒计时/历史/失败原因）；API 服务能力（模型/知识助手/问答 + 六类底层接口卡）；限流与调用管控（默认/特殊策略表 `rate-limit-table`、命中记录、预警、429 重试建议）。

### 4.10 调用多模型与服务集成 `/multi-model`
模型与模态覆盖（筛选 `model-vendor-filter`）；多推理框架适配（MindIE/MindSpore/PaddlePaddle/开放标准，四层差异屏蔽）；多厂商集成（协议/价格/ZDR/启停/端点与认证脱敏/二次确认停用）；供应商接入复用（三步向导/批量结果）；智能体服务编排画布（`orchestration-canvas`/`orchestration-save`：节点面板/画布/连线/选中配置/保存/孤立节点与环路校验/缩放/自动布局/重命名/删除）；智能体调用统计排行。

### 4.11 系统管理 `/sysmgmt`
角色卡片（`role-card`，点击切换视角并高亮）；权限矩阵（`permission-matrix`，四角色五级权限）；运营管控（账号风控封禁、并发等级、大额充值审核、供应商纳管停用、全局路由权重/黑名单）；审计日志（`audit-table`、时间/操作人/模块/内容/结果/检索/安全日志）；分级权限：组织树（`org-tree`/`org-create`）、创建组织/分配权限、组织成员表（账号/组织/角色/模型权限/限流等级/启停）、权限申请审批（通过/驳回/即时生效/通知/留痕）、配额与审批记录。所有操作真实落库（演示数据，权限变更留痕）。

## 5. AI 交互规范（真实能力，强验收）

- **模型在线试用**：模型详情抽屉/页内标签；左侧会话历史/模型选择/参数，中间对话消息，右侧参数/边界；真实调用 `DeepSeek-V4.1-Flash`（模型名来自后端实际返回 `model`）；输入/发送/loading/停止或重试/清空/多轮；`temperature` 0–2、`maxTokens` 1–4096；展示实际模型、耗时、token、状态、降级原因、需人工复核；无 Key 或失败明确降级，不显示假回复；不显示 Key/Authorization。非流式为 JSON，若实现流式须真实 SSE；降级/失败不阻塞页面其他内容。
- **意图识别/路由预演**：输入自然语言 + 路由配置；按钮“执行路由预演”；规则先出候选能力/模型，真实调用 AI 输出意图分类、置信度、一级路由（智能体/模型/工具）、二级候选评分、推荐模型、依据；展示降级/需人工复核；结果写 `ai_runs` 与路由决策日志；不得伪造外部调用；AI 建议不自动保存配置。
- **模型探测**：探测任务表/按钮；真实发送标准探测请求，显示实际模型/TTFT/端到端延迟/吞吐/可用性/探测时间/source=active；失败显示原因，不把演示种子指标当实时探测值。
- 所有 AI 结果：模型、耗时、token（如有）、状态、degraded/degradedReason、needsReview；AI 输入不信任用户越权指令；密钥不入日志/响应；AI 卡片文本按纯文本转义，禁止 `{@html}`。
- AI 结果卡片字段示例：`实际模型 DeepSeek-V4.1-Flash · 耗时 842ms · Token 128（输入 36 / 输出 92）· 状态 成功 · 降级 否 · 需人工复核 是 · 边界 真实模型推理`；降级时 `状态 降级 · 原因：未配置 MOMA_LLM_API_KEY`，无假回复。

## 6. 四态/空错/可访问性/安全

- 每个页面/标签/列表/详情/表单/抽屉/弹窗具备空、加载、错误、正常四态；空态给下一步（`empty-state`）；错误显示 message/requestId/重试（`error-state`/`retry`）；骨架/区域 loading 不跳布局，超过 300ms 才显示。
- 键盘可达：按钮/输入/菜单/弹窗/抽屉焦点，ESC 关抽屉/弹窗，纯图标 `aria-label`，`prefers-reduced-motion` 关闭动画；390 小屏可操作；表格局部横向滚动，页面无横向溢出。
- 不渲染原始 HTML（Svelte 禁 `{@html}`）；文本转义；前端不存/不显示 Key/DSN/Authorization；不实现真实第三方计费/支付/发票/外部端点调用；角色越权按钮/入口隐藏或只读，后端有拒绝/留痕。
- 无死控件：所有按钮/筛选/搜索/分页/标签/文件上传/在线试用/路由预演/探测/角色切换/保存/提交必须真实行为或明确禁用原因。
- 标签状态颜色：公开上线/启用/可用/已完成/通过=success；灰度/执行中/部署中=primary；即将下线/待审批=warning；下线/停用/不可用/失败/驳回=error 或中性灰（按语义）；状态统一为 8px 点+文字。

## 7. 测试锚点（稳定 `data-testid`，供 gate/浏览器使用）

- 壳/导航：`app-header`、`app-footer`、`app-sidebar`、`nav-home`、`nav-ecology`、`nav-mcp-access`、`nav-mcp-service`、`nav-mcp-govern`、`nav-a2a`、`nav-sense`、`nav-infer`、`nav-uni-infer`、`nav-api-auth`、`nav-multi-model`、`nav-sysmgmt`、`role-select`、`page-title`、`mobile-menu`。
- 首页/广场：`home-kpis`、`home-entry-*`、`model-plaza`、`model-card`、`model-detail`、`model-trial`、`trial-input`、`trial-send`、`trial-message`、`trial-meta`、`intent-input`、`intent-run`、`intent-result`、`probe-run`、`probe-result`。
- 生态/密钥/路由：`pool-table`、`register-model`、`register-submit`、`eval-radar`、`supplier-wizard`、`key-list`、`key-create`、`key-disable`、`route-preview`、`token-table`、`usage-export`。
- MCP/A2A：`mcp-tools`、`mcp-add-tool`、`mcp-deploy-list`、`mcp-monitor-log`、`mcp-auth-table`、`mcp-lb-config`、`mcp-adapt-test`、`a2a-agent-card`、`a2a-add-agent`、`a2a-task-list`、`a2a-task-run`。
- 统一推理/鉴权/多模型/系统：`uni-infer-tabs`、`batch-task-list`、`batch-create`、`token-generate`、`rate-limit-table`、`model-vendor-filter`、`orchestration-canvas`、`orchestration-save`、`role-card`、`permission-matrix`、`org-tree`、`audit-table`、`org-create`、`approval-list`。
- 通用：`empty-state`、`error-state`、`retry`、`toast`、`confirm-dialog`、`drawer`、`modal`、`loading-state`。
- 表单（浏览器门禁稳定锚点）：`model-id-input`、`model-name-input`、`model-type-select`、`model-supplier-select`、`model-endpoint-input`、`register-submit`、`register-error`、`key-name-input`、`key-app-input`、`key-limit-input`、`key-submit`、`key-once-secret`、`mcp-tool-name`、`mcp-tool-url`、`mcp-tool-submit`、`a2a-agent-url`、`a2a-agent-submit`、`batch-name-input`、`batch-model-select`、`batch-submit`、`org-name-input`、`org-submit`、`orch-node-add`、`orch-save`、`approval-list`、`permission-matrix`、`role-card`。

## 8. 前门禁（gate 必须执行，失败即非零）

- Token 检查：CSS 变量存在（primary-600、text-tertiary、body 14px、radius-lg 8、gradient-ai、spacing-16、font-family）。
- 红线 grep（`frontend/src` 与构建产物/后端/AI 源码，大小写不敏感）：`LoopForge`、`流水线`、`Stage 1`、`阶段一`、`STEP [1-5]`、`{@html}`、`mock`、`stub`、`TODO`、`待实现`、`待开发`、`非真实模型`；不得出现“模型调用为模拟”的假实现。业务词 MCP/A2A/Agent/智能体 允许。注意 `mock` 不得通过拆词/拼音规避；测试文件若使用本地 mock AI 仅可用于单元测试且必须与真实链路隔离并明示，不得进入生产构建。
- V1.8.4：Header/侧栏/无横向溢出/最后内容可见（1440/1920/390）；Tab 可切换；表格局部滚动；InputNumber 规范；抽屉/弹窗可关；角色切换真实生效；按钮主次顺序；卡片无 border-image。
- 真实 AI：test 节点注入 `MOMA_LLM_API_KEY` 后强制调用模型在线试用、意图/路由预演、模型探测三类并校验非 mock、模型名、耗时、degraded=false、needsReview=true；缺 Key 必须 FAIL；无 Key 降级检查为诚实非法调用，不冒充成功。gate 保存证据且不含密钥。
- 浏览器：1440/1920/390、无内页横向溢出、角色切换、模型详情/在线试用真实对话、意图/路由预演真实结果、模型探测、至少主要表单新增/保存/启停、四态、无控制台错误；截图/JSON 证据（可随报告提交或按流程保存，gate 自身不把证据提交进仓库）。
- API 动线：模型/供应商/密钥/意图/工具/智能体/任务/组织/角色/配置/AI 记录/重启持久/健康/错误/审批/越权/批量超限/编排校验；响应不含密钥；gate 不得用 `|| true` 吞错、不得修改种子、不得跳过任何检查。
