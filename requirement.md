# MoMA 开放平台 · 需求规格（spec 节点冻结版）

> 版本：V1.0 · 2026-12-25 · 真源：两份 PRD（推理服务标准工具链 / 行业应用引擎工具链）、可交互原型、`docs/requirement/overview.md`、`docs/ui-spec.md`、设计系统 V1.8.4、`data/seed/`。本文件为可执行验收基线；与原型冲突时功能以 PRD 为准、页面字段/标签以原型为基线、UI 以 V1.8.4 为准。

## 1. 范围与非目标

**范围（V1 全量）**：30007 `/moma/` 标品化 SPA（base `/moma/`）+ API `/moma/api/v1` + Go 后端 18150 + FastAPI AI 18151 + MySQL 8 库 `moma`（测试 SQLite）。11 个业务模块 / 12 条主路由：平台首页 `/`；行业应用引擎工具链 6 模块 `/ecology`、`/mcp-access`、`/mcp-service`、`/mcp-govern`、`/a2a`、`/sense`；推理服务标准工具链 3 模块 `/infer`（总览）、`/uni-infer`（统一推理）、`/api-auth`、`/multi-model`；系统管理 `/sysmgmt`。原型独立子页 `/protocol`、`/mcp`、`/mcp-resource`、`/mcp-template`、`/mcp-deploy`、`/mcp-monitor`、`/mcp-scale`、`/mcp-secgroup`、`/mcp-auth`、`/mcp-lb`、`/mcp-adapt`、`/proto-synergy` 全部可直达或作为页内标签/子页，刷新可达。原型全部页内标签、卡片、表格、筛选、搜索、分页、表单、步骤、开关、抽屉/弹窗、角色切换均须有真实行为或明确禁用原因。

**真实 AI（强制，三类）**：真实调用 DeepSeek-V4.1-Flash（OpenAI 兼容网关；仅环境变量 `MOMA_LLM_API_KEY` / `MOMA_LLM_BASE_URL` / `MOMA_LLM_MODEL`）：①模型在线试用（多轮、temperature、max tokens，非流式 JSON 或真实 SSE）；②意图识别与路由预演（规则先出候选能力/模型，AI 做意图分类/置信度/一级能力类型/候选模型/推荐与依据，写 `ai_runs`）；③模型探测（真实发送探测请求，记录模型/延迟/token/可用性/时间，失败明确原因）。可扩展，不得低于三类。

**非目标**：模型训练/数据标注/硬件部署；真实计费结算、支付、发票；真实外网 MCP/A2A 工具或供应商调用（只登记演示端点，默认离线，不假称已调用）；匿名绕过密钥的公网推理；全局检索/帮助中心/在线接口调试面板；内部研发流程化引导（不得以强制向导取代导航）。

## 2. 角色与权限矩阵

角色切换在顶栏 `role-select` 与系统管理角色卡即时生效（菜单、按钮只读/可操作、数据范围、接口鉴权同步）。无权限入口不展示、不可达；直访跳无权限页；后端越权返回 403 并写 `audit_events`（security=true），短时多次越权触发安全提示。

| 能力域 | 平台管理员 L4 | 运营人员 L3 | 应用开发者 L2 | 访客 L1 |
|---|---|---|---|---|
| 平台首页/公开模型广场与排行/公开模型详情 | 管理 | 运营 | 可操作/只读公开 | 只读公开 |
| 模型注册/校验/评估/准入/上下架、供应商纳管、供应商快速接入 | 管理 | 可运营 | 无权限 | 无权限 |
| 调用密钥/路由偏好/预演/调用统计/在线试用 | 管理 | 可运营 | 仅本人应用/密钥可操作 | 无权限 |
| 模型探测/意图分类/智能路由/故障转移/限流策略 | 管理 | 可运营 | 只读（预演可用） | 无权限 |
| MCP 工具/资源/模板/部署/监控/认证/转换 | 管理 | 可运营 | 创建者范围内可操作 | 无权限 |
| A2A 智能体接入/任务/互操作测试 | 管理 | 可运营 | 可操作 | 无权限 |
| 统一推理/批量推理/API 服务能力/多厂商集成/编排 | 管理 | 可运营 | 可操作 | 无权限 |
| 系统管理菜单、组织/权限/审批/账号风控/审计 | 管理 | 只读运营视图+审批（按授权） | 无权限 | 无权限 |
| 菜单可见 | 全部 | 除系统管理管理操作外全部 | 首页+行业工具链+推理工具链 | 首页+生态汇聚公开视图 |

权限等级枚举：`none` 无权限 / `read` 只读 / `operate` 可操作 / `operate_ops` 可运营 / `manage` 可管理。后端所有写接口按角色与资源归属二次校验；AI 结果永不自动提交配置。

## 3. 页面/动作/API/落库/反馈/失败（业务场景 ≥14，含异常）

| ID | 场景 | 页面·动作 | API | 落库 | 反馈 | 失败/异常 |
|---|---|---|---|---|---|---|
| S-01 | 模型注册与重复校验 | 生态汇聚→模型资源池→注册模型 | `POST /models`、`POST /models/validate` | `models`、`model_versions`、`audit_events` | 成功回到清单待校验；字段就地报错 | 重复 ID 409“模型 ID 已存在”；格式错误 422 字段级 |
| S-02 | 模型七环节/准入六步/上下架 | 模型资源池、准入机制→发起/推进/驳回 | `POST /models/{id}/admit`、`PATCH /models/{id}/status` | `models`、`admission_flows/steps`、`audit_events` | 状态标签+操作记录（人/时间/原因） | 非法跳转 409；驳回必须原因；放行仅合法状态 |
| S-03 | 四维评估与复评 | 四维能力评估→发起复评 | `POST /models/{id}/evaluate` | `model_evaluations`、`models.score/grade` | 雷达/维度卡/记录更新 | 单维低于阈值提示“触发下架评审”；原因必填 |
| S-04 | 供应商三步接入/批量结果 | 生态汇聚→供应商快速接入 | `POST /suppliers`、`POST /suppliers/batch`、`POST /suppliers/{id}/probe` | `suppliers`、`supplier_batches`、`audit_events` | 步骤条+逐项成功/失败报告 | 端点不可用记录原因，单项失败不影响其他项 |
| S-05 | 模型在线试用（真实 AI） | 模型详情/广场→在线试用 | `POST /models/{id}/trial` | `ai_runs`（kind=model_trial） | 真实回复+模型/耗时/token/状态/降级/需复核 | 无 Key/超时/非法输出→degraded=true、原因可见、无假回复；不阻断浏览 |
| S-06 | 意图识别与路由预演（真实 AI） | 路由偏好/模型实时感知→执行路由预演 | `POST /routing/preview` | `ai_runs`（intent_route）、`audit_events` | 意图/置信度/一级/候选/推荐/依据/降级/需复核 | 规则候选始终返回；AI degraded 仍展示规则结果与原因；不声称调用外部智能体 |
| S-07 | 模型探测（真实 AI） | 模型实时感知→模型探测→探测 | `POST /models/{id}/probe`、`GET /probes` | `probes`、`ai_runs`（model_probe） | 真实模型/延迟/token/可用性/时间；窗口切换 | 失败→status=failed 且展示原因；种子指标不得冒充实时探测 |
| S-08 | 调用密钥创建/停用/越权 | 生态汇聚→Token 运营→密钥；API 鉴权 | `POST /api-keys`、`POST /api-keys/{id}/disable`、`POST /api-auth/tokens` | `api_keys`、`key_token_history`、`audit_events` | 创建后仅一次完整展示+复制；列表脱敏 | 停用后调用 403；停用不可逆；密钥不存在/签名错/过期返回 401/403 |
| S-09 | 路由偏好与限流 | Token 运营/API 鉴权/实时感知→保存/预演 | `PUT /routing/preferences`、`GET/PUT /rate-limit-policies` | `route_preferences`、`rate_limit_policies`、`audit_events` | 保存即时生效提示；413? 429+重试建议 | 非法组合（强制白名单为空）422；超限 429；批量不受实时限流 |
| S-10 | MCP 工具接入/握手失败/仅创建者可见 | MCP 资源与工具接入→添加工具 | `POST /mcp/tools`、`POST /mcp/tools/{id}/refresh` | `mcp_tools`（skills/status/error）、`audit_events` | 握手成功并展示技能；失败显示环节+原因+重试 | 地址/认证失败→状态不可用；非创建者不可见/操作 403 |
| S-11 | MCP 模板/部署/扩展/回滚 | MCP 服务构建与部署→模板/部署/升级 | `POST /mcp/deployments`、`POST /mcp/services/{id}/scale`、`/rollback` | `mcp_templates`、`mcp_deployments`、`mcp_servers` | 进度步骤条；失败原因；回滚确认 | 资源校验不通过禁止启动 422；回滚失败转人工并生成告警 |
| S-12 | MCP 监控/告警/认证/路由/转换 | MCP 运行监控与治理各标签 | `/mcp/alerts`、`/mcp/credentials`、`/mcp/route-policy`、`/mcp/conversions/test` | `mcp_alerts`、`mcp_credentials`、`mcp_route_policies`、`conversion_rules`、`audit_events` | 告警处置回写；凭据一次展示；转换完整性与缺失字段提示 | 未认证/越权拦截并告警；规则校验失败 422；丢失字段显式标记 |
| S-13 | A2A 智能体接入与任务 | A2A 协议与协同→能力发现/任务 | `POST /a2a/agents`、`POST /a2a/tasks`、`POST /a2a/tasks/{id}/cancel` | `a2a_agents`、`a2a_tasks` | AgentCard 展示；任务状态时间线/消耗 | 版本不匹配/获取失败拒绝并标记不可用；非法状态跳转 409；超时可查询补取 |
| S-14 | 批量推理上传超限/取消 | 统一推理服务→批量推理 | `POST /infer/batch-tasks`、`POST /infer/batch-tasks/{id}/cancel` | `batch_tasks` | 排队/进度/结果/失败行号 | 超 100MB 或 >5 万条 413/422 并提示上限；非法 jsonl 拒绝 |
| S-15 | 三层密钥/动态令牌/API 服务 | API 鉴权与调用→令牌生成/API 服务 | `POST /api-auth/tokens`、`GET /api-service/capabilities` | `key_token_history`、`audit_events` | 输出 Authorization 与倒计时；每次签名不同 | 签名无效/过期/已停用 401/403；历史不回显密钥明文 |
| S-16 | 多厂商/多框架/编排画布 | 调用多模型与服务集成→厂商/编排 | `GET /multi-model/overview`、`PUT /orchestrations/{id}` | `suppliers`、`orchestrations`、`audit_events` | 保存编排，孤立节点/环路提示 | 环路/孤立入口 422；停用供应商需确认且不参与路由 |
| S-17 | 组织/成员/权限申请审批驳回 | 系统管理→分级权限→组织/审批 | `POST /sys/orgs`、`PATCH /sys/members/{id}`、`POST /sys/approvals/{id}/decide` | `orgs`、`users`、`approvals`、`audit_events` | 通过即时生效并通知；驳回原因可见 | 驳回必须原因；越权 403+安全日志；审批结果不可改 |
| S-18 | 角色切换与越权拦截 | 任意页顶栏/系统管理角色卡 | 全部 API `X-MoMA-Role`；`GET /sys/permissions` | `audit_events` | 菜单/按钮/数据范围即时刷新；越权提示 | 403 不返回业务数据；直访无权限路由回首页/无权限态 |
| S-19 | 空/错/加载/正常四态 + 重启持久 | 所有页面/列表/详情/抽屉 | 各查询接口 | 全部业务表 | 空态给下一步、错误含 requestId+重试、加载不跳布局 | 后端重启后已创建模型/密钥/组织/工具/AI 记录仍在；DB 故障显示错误态 |
| S-20 | AI 安全与密钥不泄漏 | AI 三类、日志、列表、导出 | `/ai/runs`、`/models/{id}/trial` 等 | `ai_runs`（不存 Key/Authorization） | 所有 AI 结果展示模型/耗时/token/状态/degraded/needsReview | 无 Key/超时/非法 JSON/上游错误→degraded；日志/DB/响应无 `MOMA_LLM_API_KEY`/Authorization/DSN |

## 4. 状态机（非法跳转一律 409 并留痕）

- **模型**：`待校验 → 灰度 → 公开上线 → 即将下线 → 下线`；`待校验` 可驳回/重提；下线只读保留历史，不可回到公开上线（需新版本/新申请）。灰度仅指定测试应用可见，不进公开广场。
- **准入**：`进行中(步骤 1..6) → 通过 | 不通过`；步骤结论/办理人不可修改，仅可追加说明；驳回后可重新提交新申请。
- **评估**：`常规(月度) | 即时(版本/故障) | 人工`；结论 `通过 | 待改进 | 不通过`；规则：综合 ≥85 通过、70–84 待改进、<70 不通过，单维 <60 触发下架评审（阈值可配置）。
- **供应商**：`启用 ↔ 停用`（停用需确认，不参与路由，历史保留）；批量接入项 `通过 | 失败 | 待整改`，可单项重试。
- **MCP 工具**：`握手中 → 可用 ↔ 不可用`；握手失败保留原因可重试/更新后再上线；不可用工具不可调用。
- **MCP 部署**：`待部署 → 部署中 → 部署成功 | 部署失败`；`取消` 仅未开始/执行中；升级 `灰度试点→放量→全量`，失败自动回滚或转人工。
- **A2A 任务**：`submitted(已接收) → working(执行中) → completed | failed | canceled`；不可跳变；超时可查询补取。
- **批量推理**：`queued(排队中) → running(执行中) → completed | failed | canceled`；排队可取消；计量口径与实时一致。
- **API 密钥**：`启用 → 停用`（不可逆）；动态令牌 `有效 → 过期`；每请求签名不同。
- **AI Run**：`ok | degraded | error`；`degraded=true` 必有 `degradedReason`；所有结果 `needsReview=true`，不得自动写配置。

## 5. AI 验收（真实三类 + 降级 + 安全 + 复核）

1. **真实强制**：gate/test 节点必须注入 `MOMA_LLM_API_KEY`（缺失即 FAIL，禁止无 Key 通过）。三类调用均真实请求 OpenAI 兼容网关，模型取 `MOMA_LLM_MODEL`（默认 `deepseek-v4.1-flash`），响应展示实际模型、耗时、token、状态、降级、需复核；`status=ok`、`degraded=false`、`needsReview=true`、`boundary` 含“真实模型推理/需人工复核”。禁止 mock/stub/静态假回复/种子指标冒充。
2. **模型在线试用**：`messages[]` 支持多轮，`temperature` 0–2、`maxTokens` 1–4096；非流式 JSON 或真实 SSE（SSE 需逐事件真实透传）；返回 `reply` 来自模型；失败不得编造。
3. **意图路由**：后端先按规则给候选能力/模型（`ruleCandidates`），AI 输出意图分类/置信度/`l1Type`(agent|model|tool)/候选评分/`recommended`/`reason`；非法输出经 schema 校验失败即 degraded，保留规则候选；结果写 `ai_runs`；不得声称调用外部 MCP/A2A/智能体。
4. **模型探测**：真实发送最小 chat 探测请求，记录 `model/ttftMs/latencyMs/promptTokens/completionTokens/totalTokens/available/probedAt/source=active`；失败 `available=false` + 原因，不能使用种子 ttft/tps 冒充。
5. **无 Key/异常降级**：无 Key、上游超时（推理 30s 上限）、HTTP 错误、非法 JSON/字段缺失时返回 `degraded=true`、`degradedReason` 明确、`needsReview=true`，规则/浏览/列表功能不阻塞。无 Key 不得返回看似成功的假回复。
6. **安全**：`MOMA_LLM_API_KEY`/Authorization/DSN 不入库、日志、响应、导出、前端 bundle；密钥列表脱敏；AI 输入不信任用户越权指令；内容安全提示；不渲染原始 HTML。

## 6. 验收矩阵（A-xx）

| 编号 | 验收项 | 方式/命令或路径 | 证据要求 |
|---|---|---|---|
| A-01 | 契约与文档 | `python3 scripts/contract.py check` | requiredPaths 全在、openapi 3.x 可解析、delivery 键/端口/路径一致 |
| A-02 | 种子与演示边界 | `bash scripts/seed-demo.sh --check` / gate | 9 模型/4 供应商/3 密钥/4 意图/4 工具/5 智能体/4 任务/4 角色及补充 demo 数据、`demoData=true`、无密钥 |
| A-03 | Go 质量 | `go vet ./...`、`go test ./... -count=1`、`go build ./...` | 全通过，无跳过真实 AI 用例 |
| A-04 | 前端质量 | `npm run check`、`npm run build` | Svelte 5/TS 0 error；构建产物无红线词 |
| A-05 | AI 质量 | `pytest -q`（ai/） | 真实调用与降级单测通过（需 Key） |
| A-06 | 红线 | gate grep `frontend/src|backend|ai` | 无 LoopForge/流水线/Stage 1/阶段一/STEP 1-5/`{@html}`/mock/stub/TODO/待实现/待开发/非真实模型 |
| A-07 | V1.8.4 token/组件 | 静态检查 tokens.css + 浏览器 | primary-600、text-tertiary、body 14/22、radius-lg 8、gradient-ai、spacing-16、字体栈；InputNumber/Select/Table/按钮顺序/无 border-image |
| A-08 | 响应式与滚动 | 浏览器 1440/1920/390 | 无页面横向溢出、表格局部滚动、滚到底最后内容完整、抽屉/弹窗 ESC 可关 |
| A-09 | 角色切换与越权 | 浏览器 `role-select` + curl 403 | 四角色菜单/按钮/数据范围变化；越权 403+审计；访客无试用按钮 |
| A-10 | 真实 AI-试用 | `curl POST /models/{id}/trial` + 浏览器 `trial-send` | `status=ok,degraded=false,needsReview=true`、模型名含配置模型、耗时>0、token>0、真实回复非空 |
| A-11 | 真实 AI-意图路由 | `curl POST /routing/preview` + 浏览器 `intent-run` | 意图/置信度/L1/候选/推荐/依据；`ai_runs` 有记录；非 mock |
| A-12 | 真实 AI-探测 | `curl POST /models/{id}/probe` + 浏览器 `probe-run` | 真实延迟/token/可用/时间；失败明确原因；不冒用种子 |
| A-13 | 无 Key 降级 | 无 Key AI/后端实例 | `degraded=true`、原因含未配置 Key、无假回复、needsReview=true；gate 不得因此跳过 |
| A-14 | API 动线-CRUD | curl 模型/供应商/密钥/意图/工具/智能体/任务/组织/成员/审批/配置/编排/AI 记录 | 每类创建→查询→更新/动作→列表可见；错误码正确 |
| A-15 | 审批驳回/越权/停用不可逆 | curl | 驳回需原因且状态正确；密钥停用后调用 403；越权 403+审计 |
| A-16 | MCP/A2A/批量/编排 | curl + 浏览器 | MCP 握手失败/重试/仅创建者；A2A 任务状态；批量超限拒绝/取消；编排环路拒绝 |
| A-17 | 重启持久化 | 停/启后端进程后查询 | 新建模型/密钥/组织/工具/A2A 任务/AI Run 仍在 |
| A-18 | 健康/元信息/错误体 | `GET /health`、`GET /meta`、404/422/403/429 | 成功 envelope `{requestId,boundary,data}`；错误 `{error,requestId,timestamp}` |
| A-19 | 密钥不泄漏 | gate 扫描响应/日志/DB/前端 bundle | 无 `MOMA_LLM_API_KEY` 值、Authorization 明文、DSN；列表密钥脱敏 |
| A-20 | 浏览器全模块动线 | Playwright 1440/1920/390 | 11 模块/子页可达；首页/广场/生态/密钥/路由/MCP/A2A/推理/鉴权/多模型/系统管理关键操作；无 console error |
| A-21 | 四态 | 浏览器/故障注入 | 空态有下一步、错误态含 requestId+重试、loading 不跳布局、正常可操作 |
| A-22 | 演示/真实边界标注 | 页面/API 检查 | 页脚“演示数据 · 2026-12 · 真实模型推理 · 需人工复核”；AI 卡片含实际模型/边界；种子指标标注演示 |
| A-23 | 构建/部署契约 | `docker compose -f deploy/docker-compose.yml config` | 端口 18150/18151、库 `moma`、nginx `/moma/` 与 `/moma/api/`、env 示例无真实密钥 |
| A-24 | 打包/健康检查 | `bash scripts/package.sh`、`bash scripts/healthcheck.sh` | 包内容完整无证据/密钥；健康检查 200 |

## 7. 不可接受项（任一即阻断）

- 只做首页/少数页面；原型标签/子页不可达；死控件、假 toast、前端硬编码假数据覆盖后端。
- 用 mock/stub、静态文案、规则桩、种子指标冒充真实模型调用或模型探测；无 Key 仍声称成功。
- AI 结果缺少实际模型/耗时/token/状态/degraded/needsReview；密钥进入库/日志/响应/bundle。
- 角色切换不生效、越权可写、停用密钥仍可调用、审批/上下架无审计。
- 出现 LoopForge/流水线/Stage 1/阶段一/STEP/`{@html}`/待实现等红线词（MCP/A2A/Agent/智能体为业务词允许）。
- 出现横向溢出、滚动截断、最后内容不可见、抽屉/弹窗无法关闭、四态缺失。
- 修改 `data/seed` 迎合 gate、削弱 gate、跳过真实 AI、伪造浏览器/接口证据、`|| true` 吞错。
