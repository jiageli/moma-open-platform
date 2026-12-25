# MoMA AI 服务（FastAPI · 18151）

真实模型能力服务：模型在线试用、意图识别与路由预演、模型探测，以及 OpenAI 兼容统一推理入口。所有真实能力均通过 httpx 请求上游 OpenAI 兼容网关（DeepSeek-V4.1-Flash），无 Key、超时、上游非 2xx、非法 JSON、字段缺失/越界或空回复均诚实降级，不返回伪造回复。

## 环境变量

| 变量 | 默认值 | 说明 |
|---|---|---|
| `MOMA_AI_ADDR` | `:18151` | 服务监听地址（沙箱 gate 由启动脚本传入端口） |
| `MOMA_LLM_API_KEY` | 空 | 上游模型 Key；仅本进程读取，不入库、日志、响应、错误体 |
| `MOMA_LLM_BASE_URL` | `http://36.137.99.178:30005/v1` | OpenAI 兼容网关基址；也接受完整的 `/chat/completions` 地址 |
| `MOMA_LLM_MODEL` | `DeepSeek-V4.1-Flash` | 实际调用与展示模型名（上游返回模型名优先作为 `actualModel`） |
| `MOMA_LLM_TIMEOUT_SECONDS` | `60` | 上游单次请求超时（秒） |
| `MOMA_LLM_MAX_TOKENS` | `2048` | 请求未显式传入 maxTokens/max_tokens 时的默认值 |
| `MOMA_LLM_MAX_RETRIES` | `1` | 仅连接失败时重试次数（4xx/5xx、超时不重试） |

## 接口

任务契约路径与后端兼容路径同时注册，响应字段为超集，便于 Go 后端直接转发并补充 `aiRunId`：

| 能力 | 路径 |
|---|---|
| 健康检查 | `GET /health`、`GET /moma-ai/api/v1/health` |
| 模型在线试用 | `POST /v1/trial`、`POST /v1/model-trial`、`POST /moma-ai/api/v1/model-trial`、`POST /moma-ai/api/v1/trial` |
| 意图识别与路由预演 | `POST /v1/intent-route`、`POST /v1/model-intent-route`、`POST /moma-ai/api/v1/intent-route`、`POST /moma-ai/api/v1/model-intent-route` |
| 模型探测 | `POST /v1/probe`、`POST /v1/model-probe`、`POST /moma-ai/api/v1/model-probe`、`POST /moma-ai/api/v1/probe` |
| OpenAI 兼容推理 | `POST /v1/chat/completions`、`POST /moma-ai/api/v1/chat/completions` |
| 模型列表 | `GET /v1/models` |

### 1. 模型在线试用

请求（兼容 `maxTokens` / `max_tokens`、`modelId` / `model_id` / `model`）：

```json
{
  "messages": [{"role": "user", "content": "水稻叶片发黄如何追肥？"}],
  "modelId": "moma-agri-72b",
  "temperature": 0.2,
  "maxTokens": 128,
  "stream": false
}
```

返回包含：`reply`、`actualModel`、`configuredModel`、`model`、`modelRequested`、`modelReturned`、`status`、`degraded`、`degradedReason`、`latencyMs`、`usage`（同时提供 `promptTokens/completionTokens/totalTokens` 与 `prompt_tokens/completion_tokens/total_tokens`）、`needsReview`、`boundary`、`messages`、`safetyNotice`。`stream=true` 时真实转发上游流式 chunk，并以 `data: [DONE]` 结束，降级事件不含伪造文本。

### 2. 意图识别与路由预演

请求（同时接受 `query` / `input`、`routePref` / `route_pref`、`candidates` / `ruleCandidates` / `models`、`intents`）：

```json
{
  "query": "水稻叶片出现黄斑，如何判断病害并施肥？",
  "routePref": {"strategy": "均衡"},
  "candidates": ["moma-agri-72b", "agri-crop-13b"]
}
```

规则层始终先产出 `ruleCandidates`、兜底意图/目标能力/备选与推荐模型；真实 AI 只做意图分类、置信度、一级类型（`agent|model|tool`）、候选评分、推荐与依据。AI 输出必须是严格 JSON：解析/字段校验失败自动重试一次；推荐模型不在规则候选集时按硬约束拒绝；仍失败则保留规则结果并 `degraded=true`。返回包含 `intent`、`intentName`、`confidence`、`capability`、`targetCapability`、`backup`、`backupCapability`、`l1Type`、`recommendedModel`、`selected`、`candidates`、`ruleCandidates`、`reason`、`rationale`、`status`、`degraded`、`degradedReason`、`model`、`latencyMs`、`usage`、`needsReview`、`boundary`、`executionNote`（明确未执行外部智能体/MCP/A2A/供应商调用）。

### 3. 模型探测

请求（`prompt` 或 `messages` 均可；默认提示为“只回复ok”，默认 `max_tokens=16`）：

```json
{"modelId": "moma-agri-72b", "prompt": "只回复ok"}
```

真实发送最小 chat 请求并测量首包/总耗时，返回 `ok`、`available`、`status`（`正常` / `不可用`）、`source=active`、`modelId`、`model`、`actualModel`、`configuredModel`、`ttftMs`、`e2eMs`、`latencyMs`、`tps`、`availability`、`tokens`、`totalTokens`、`promptTokens`、`completionTokens`、`probedAt`、`error`、`degraded`、`degradedReason`、`needsReview`、`boundary`。失败时 `available=false` 且保留明确原因，不使用种子指标替代。

### 统一推理 `/v1/chat/completions`

OpenAI 兼容请求与响应（`id/object/created/model/choices/usage`），并附带 `status`、`degraded`、`degradedReason`、`latencyMs`、`needsReview`、`boundary`。无 Key/上游失败时 `choices=[]`、`status=degraded`，不返回伪造内容。

## 安全与降级

- 系统提示固定为中文平台边界，优先于用户消息；调用方传入的 `system` 消息会被降级为普通上下文，不能覆盖平台规则；检测到越权/套取密钥类指令时追加系统保护提示。
- 输入校验：messages 1–24 条、单条 ≤8000 字符、总长 ≤32000 字符；temperature 0–2；maxTokens 1–4096；query ≤4000 字符；probe prompt ≤1000 字符；列表长度上限；非法输入返回 `422` 与字段级错误（不回显输入内容）。
- 密钥只出现在发往上游的 `Authorization` 请求头；响应、错误信息、日志、异常与脱敏后的证据均不含 Key/Bearer/DSN。上游错误信息与模型回复均经过脱敏。
- 所有结果 `needsReview=true`、`boundary.label` 包含“演示数据 · 2026-12 · 真实模型推理 · 需人工复核”，AI 不自动写任何配置。
- AI 服务不连接数据库。后端调用本服务后负责写入 `ai_runs`、`probes(source=active)`、`audit_events`，并在响应中补充 `aiRunId`。

## 运行与测试

```bash
cd ai
python3 -m venv .venv
.venv/bin/pip install -q -i https://mirrors.cloud.tencent.com/pypi/simple -r requirements.txt

# 单测（上游响应通过注入 httpx transport 仅用于单测，不访问网络）
.venv/bin/pytest -q

# 启动服务（真实调用需外部注入 Key；MOMA_AI_ADDR 默认 :18151）
MOMA_AI_ADDR=:18151 MOMA_LLM_API_KEY="$MOMA_LLM_API_KEY" \
MOMA_LLM_BASE_URL="${MOMA_LLM_BASE_URL:-http://36.137.99.178:30005/v1}" \
MOMA_LLM_MODEL="${MOMA_LLM_MODEL:-DeepSeek-V4.1-Flash}" \
.venv/bin/uvicorn app.main:app --host 0.0.0.0 --port 18151

# 也可直接使用入口（读取 MOMA_AI_ADDR，默认 :18151）
.venv/bin/python -m app

# 真实三类调用自检（无 Key 退出码 2 并如实说明，不生成伪结果）
PYTHONPATH=. .venv/bin/python scripts/real_call_check.py --output /tmp/moma-ai-realcheck.json
```

无 Key 时 `/health` 返回 `status=degraded`、`model_configured=false`；三类接口返回 `degraded=true`、`degradedReason` 明确包含未配置 Key，且不返回伪造 `reply`/探测成功结果。
