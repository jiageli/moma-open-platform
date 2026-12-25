#!/usr/bin/env python3
"""gate.sh 使用的严格断言器（真实 AI / 错误体 / 密钥扫描 / 通用 envelope）。

不吞错：任一断言失败退出非零；不在输出中打印任何密钥。
"""
from __future__ import annotations

import json
import os
import sys
from pathlib import Path

FAIL = 0


def ok(msg: str) -> None:
    print(f"  ok - {msg}")


def fail(msg: str) -> None:
    global FAIL
    FAIL += 1
    print(f"  FAIL - {msg}", file=sys.stderr)


def load(path: str):
    try:
        return json.loads(Path(path).read_text(encoding="utf-8"))
    except Exception as exc:
        fail(f"{path} 不是合法 JSON: {exc}")
        return None


def boundary_ok(d: dict, need_real: bool = True) -> bool:
    b = d.get("boundary")
    if not isinstance(b, dict):
        fail("缺少 boundary 对象")
        return False
    if b.get("needsReview") is not True:
        fail("boundary.needsReview 必须为 true")
        return False
    if need_real and b.get("realModel") is not True:
        fail("boundary.realModel 必须为 true（真实模型推理）")
        return False
    label = str(b.get("label", ""))
    for needle in ("演示数据", "真实模型推理", "需人工复核"):
        if needle not in label:
            fail(f"boundary.label 缺少 {needle}")
            return False
    return True


def envelope_ok(obj) -> bool:
    if not isinstance(obj, dict):
        fail("响应不是 JSON 对象")
        return False
    if not obj.get("requestId"):
        fail("响应缺少 requestId")
        return False
    if "boundary" not in obj:
        fail("响应缺少 boundary")
        return False
    if "data" not in obj:
        fail("响应缺少 data")
        return False
    return True


def cmd_ok(path: str) -> None:
    obj = load(path)
    if obj is None:
        return
    if envelope_ok(obj):
        if not boundary_ok(obj.get("boundary", {}), need_real=False):
            return
        ok(f"成功 envelope/boundary: {path}")


def cmd_data(path: str, expr: str) -> None:
    obj = load(path)
    if obj is None:
        return
    cur = obj
    for part in expr.split("."):
        if part == "":
            continue
        if isinstance(cur, list):
            try:
                cur = cur[int(part)]
            except Exception:
                fail(f"无法读取 {expr}（列表索引 {part}）")
                return
        elif isinstance(cur, dict):
            if part not in cur:
                fail(f"无法读取 {expr}（缺少键 {part}）")
                return
            cur = cur[part]
        else:
            fail(f"无法读取 {expr}（非对象/数组）")
            return
    if isinstance(cur, (dict, list)):
        print(json.dumps(cur, ensure_ascii=False))
    elif cur is None:
        print("")
    else:
        print(cur)


def cmd_error(path: str, code: str) -> None:
    obj = load(path)
    if not isinstance(obj, dict):
        fail(f"错误响应不是对象: {path}")
        return
    if not obj.get("requestId") or not obj.get("timestamp"):
        fail("错误响应缺少 requestId/timestamp")
    err = obj.get("error")
    if not isinstance(err, dict):
        fail("错误响应缺少 error 对象")
        return
    if err.get("code") != code:
        fail(f"错误码应为 {code}，实际 {err.get('code')!r}")
    if not err.get("message"):
        fail("错误响应缺少 message")
    if "fields" not in err:
        fail("错误响应缺少 error.fields")
    ok(f"错误体 {code}: {path}")


def check_trial(path: str) -> None:
    obj = load(path)
    if obj is None:
        return
    if not envelope_ok(obj):
        return
    d = obj.get("data") or {}
    expected_model = os.environ.get("MOMA_LLM_MODEL", "deepseek-v4.1-flash")
    if d.get("status") != "ok":
        fail(f"模型在线试用 status 应为 ok，实际 {d.get('status')!r}")
    if d.get("degraded") is not False:
        fail("模型在线试用 degraded 应为 false（真实调用）")
    if d.get("needsReview") is not True:
        fail("模型在线试用 needsReview 必须为 true")
    if not (isinstance(d.get("latencyMs"), (int, float)) and d["latencyMs"] > 0):
        fail("模型在线试用 latencyMs 必须 > 0")
    usage = d.get("usage") or {}
    if not (isinstance(usage.get("totalTokens"), (int, float)) and usage["totalTokens"] > 0):
        fail("模型在线试用 usage.totalTokens 必须 > 0")
    reply = str(d.get("reply") or "")
    if len(reply.strip()) < 10:
        fail("模型在线试用 reply 为空或过短（疑似假回复/降级冒充成功）")
    for fake in ("原型演示", "模拟响应", "mock", "stub", "待实现"):
        if fake.lower() in reply.lower():
            fail(f"模型在线试用 reply 含禁用假实现词: {fake}")
    model = str(d.get("model") or "")
    if not model:
        fail("模型在线试用缺少实际模型 model")
    elif expected_model.lower() not in model.lower() and "deepseek" not in model.lower():
        fail(f"模型在线试用实际模型 {model!r} 与预期 {expected_model!r} 不匹配")
    if not d.get("aiRunId"):
        fail("模型在线试用缺少 aiRunId（未写 ai_runs）")
    boundary_ok(d, need_real=True)
    ok(f"真实 AI 模型在线试用: model={model} latency={d.get('latencyMs')}ms tokens={usage.get('totalTokens')}")


def check_intent(path: str) -> None:
    obj = load(path)
    if obj is None:
        return
    if not envelope_ok(obj):
        return
    d = obj.get("data") or {}
    if d.get("status") != "ok":
        fail(f"意图路由 status 应为 ok，实际 {d.get('status')!r}")
    if d.get("degraded") is not False:
        fail("意图路由 degraded 应为 false（真实调用）")
    if d.get("needsReview") is not True:
        fail("意图路由 needsReview 必须为 true")
    if not d.get("ruleCandidates"):
        fail("意图路由缺少 ruleCandidates（规则候选必须始终返回）")
    if not d.get("intent"):
        fail("意图路由缺少 intent")
    conf = d.get("confidence")
    if not (isinstance(conf, (int, float)) and 0 <= conf <= 1):
        fail(f"意图路由 confidence 非法: {conf!r}")
    if d.get("l1Type") not in {"agent", "model", "tool"}:
        fail(f"意图路由 l1Type 非法: {d.get('l1Type')!r}")
    if not d.get("recommendedModel"):
        fail("意图路由缺少 recommendedModel")
    if not d.get("candidates"):
        fail("意图路由缺少 candidates 评分")
    if not d.get("reason"):
        fail("意图路由缺少 reason 依据")
    if not (isinstance(d.get("latencyMs"), (int, float)) and d["latencyMs"] > 0):
        fail("意图路由 latencyMs 必须 > 0")
    if not d.get("aiRunId"):
        fail("意图路由缺少 aiRunId")
    boundary_ok(d, need_real=True)
    ok(f"真实 AI 意图路由: intent={d.get('intent')} conf={conf} l1={d.get('l1Type')} model={d.get('recommendedModel')}")


def check_probe(path: str) -> None:
    obj = load(path)
    if obj is None:
        return
    if not envelope_ok(obj):
        return
    d = obj.get("data") or {}
    if d.get("available") is not True:
        fail(f"模型探测 available 应为 true（真实探测成功），实际 {d.get('available')!r}")
    if d.get("status") != "正常":
        fail(f"模型探测 status 应为 正常，实际 {d.get('status')!r}")
    if d.get("source") != "active":
        fail("模型探测 source 必须为 active（不得用种子指标冒充）")
    if d.get("degraded") is not False:
        fail("模型探测 degraded 应为 false")
    if d.get("needsReview") is not True:
        fail("模型探测 needsReview 必须为 true")
    if not (isinstance(d.get("latencyMs"), (int, float)) and d["latencyMs"] > 0):
        fail("模型探测 latencyMs 必须 > 0")
    if not (isinstance(d.get("totalTokens"), (int, float)) and d["totalTokens"] > 0):
        fail("模型探测 totalTokens 必须 > 0")
    if not d.get("model"):
        fail("模型探测缺少实际模型 model")
    if not d.get("probedAt"):
        fail("模型探测缺少 probedAt")
    if not d.get("aiRunId"):
        fail("模型探测缺少 aiRunId")
    boundary_ok(d, need_real=True)
    ok(f"真实 AI 模型探测: model={d.get('model')} latency={d.get('latencyMs')}ms tokens={d.get('totalTokens')}")


def check_chat(path: str) -> None:
    obj = load(path)
    if obj is None:
        return
    if not envelope_ok(obj):
        return
    d = obj.get("data") or {}
    if d.get("status") != "ok":
        fail(f"统一推理 chat status 应为 ok，实际 {d.get('status')!r}")
    if d.get("degraded") is not False:
        fail("统一推理 chat degraded 应为 false（真实模型调用）")
    if d.get("needsReview") is not True:
        fail("统一推理 chat needsReview 必须为 true")
    choices = d.get("choices") or []
    if not choices or not (choices[0].get("message") or {}).get("content", "").strip():
        fail("统一推理 chat choices[0].message.content 为空")
    usage = d.get("usage") or {}
    if not (isinstance(usage.get("totalTokens"), (int, float)) and usage["totalTokens"] > 0):
        fail("统一推理 chat usage.totalTokens 必须 > 0")
    if not d.get("model"):
        fail("统一推理 chat 缺少模型名")
    boundary_ok(d, need_real=True)
    ok(f"统一推理真实调用: model={d.get('model')} tokens={usage.get('totalTokens')}")


def check_degraded(path: str) -> None:
    obj = load(path)
    if obj is None:
        return
    if not envelope_ok(obj):
        return
    d = obj.get("data") or {}
    if d.get("degraded") is not True:
        fail("无 Key 降级场景 degraded 必须为 true")
    if d.get("needsReview") is not True:
        fail("无 Key 降级场景 needsReview 必须为 true")
    if d.get("status") not in {"degraded", "error"}:
        fail(f"无 Key 降级场景 status 应为 degraded/error，实际 {d.get('status')!r}")
    reason = str(d.get("degradedReason") or "")
    if not reason:
        fail("无 Key 降级场景缺少 degradedReason")
    if "key" not in reason.lower() and "密钥" not in reason and "未配置" not in reason:
        fail(f"无 Key 降级原因应明确为未配置/缺少 Key，实际: {reason}")
    reply = str(d.get("reply") or "")
    if reply.strip():
        fail("无 Key 降级不得返回伪造/静态 reply")
    boundary_ok(d, need_real=False)
    ok(f"无 Key 诚实降级: status={d.get('status')} reason={reason[:60]}")


def check_ai_runs(path: str, kind: str) -> None:
    obj = load(path)
    if obj is None:
        return
    if not envelope_ok(obj):
        return
    items = (obj.get("data") or {}).get("items") or []
    match = [x for x in items if x.get("kind") == kind]
    if not match:
        fail(f"ai_runs 缺少 {kind} 记录")
        return
    x = match[0]
    if x.get("status") != "ok" or x.get("degraded") is not False or x.get("needsReview") is not True:
        fail(f"ai_runs {kind} 状态不符合 ok/degraded=false/needsReview=true")
    if "boundary" not in x:
        fail(f"ai_runs {kind} 缺少 boundary")
    ok(f"ai_runs 记录 {kind}: id={x.get('id')} status={x.get('status')}")


def cmd_key_list(path: str) -> None:
    obj = load(path)
    if not isinstance(obj, dict):
        return
    text = json.dumps(obj, ensure_ascii=False)
    for forbidden in ('"apiKey"', '"signingSecret"', '"secret"', "sk-moma-9f3", "sk-sec-"):
        if forbidden in text:
            fail(f"密钥列表/响应泄露完整密钥字段/值: {forbidden}")
    items = (obj.get("data") or {}).get("items") or []
    if not items:
        fail("密钥列表为空")
    for it in items:
        if not (str(it.get("keyPrefix") or "").startswith("sk-") and "*" in str(it.get("keyPrefix"))):
            fail(f"密钥列表未掩码: {it.get('id')} keyPrefix={it.get('keyPrefix')!r}")
    ok(f"密钥列表脱敏: {len(items)} 条")


def cmd_scan_secret(paths: list[str]) -> None:
    key = os.environ.get("MOMA_LLM_API_KEY", "")
    if not key:
        fail("扫描密钥时 MOMA_LLM_API_KEY 为空")
        return
    env_dsn = os.environ.get("MOMA_DB_DSN", "")
    needles = [key]
    if env_dsn and len(env_dsn) > 12 and ("://" in env_dsn or "password" in env_dsn.lower()):
        needles.append(env_dsn)
    found = False
    for p in paths:
        base = Path(p)
        if not base.exists():
            continue
        files = [base] if base.is_file() else [f for f in base.rglob("*") if f.is_file() and ".git/" not in str(f) and "node_modules" not in str(f)]
        for f in files:
            try:
                data = f.read_bytes()
            except Exception:
                continue
            for n in needles:
                if n.encode() in data:
                    fail(f"密钥/DSN 泄漏于 {f}（未输出内容）")
                    found = True
    if not found:
        ok(f"密钥扫描通过（{len(paths)} 个路径，未输出任何密钥）")


def cmd_no_fake(paths: list[str]) -> None:
    for p in paths:
        f = Path(p)
        if not f.is_file():
            continue
        t = f.read_text(encoding="utf-8", errors="ignore").lower()
        for term in ("mock", "stub", "todo", "待实现", "待开发", "非真实模型", "loopforge", "流水线", "阶段一", "stage 1", "@html"):
            if term in t:
                fail(f"响应/产物含禁用词 {term}: {p}")


def main() -> int:
    if len(sys.argv) < 2:
        print("用法: gate_assert.py <cmd> ...", file=sys.stderr)
        return 2
    cmd = sys.argv[1]
    args = sys.argv[2:]
    if cmd == "ok":
        cmd_ok(args[0])
    elif cmd == "data":
        cmd_data(args[0], args[1])
    elif cmd == "error":
        cmd_error(args[0], args[1])
    elif cmd == "ai-trial":
        check_trial(args[0])
    elif cmd == "ai-intent":
        check_intent(args[0])
    elif cmd == "ai-probe":
        check_probe(args[0])
    elif cmd == "chat":
        check_chat(args[0])
    elif cmd == "degraded":
        check_degraded(args[0])
    elif cmd == "ai-runs":
        check_ai_runs(args[0], args[1])
    elif cmd == "key-list":
        cmd_key_list(args[0])
    elif cmd == "scan-secret":
        cmd_scan_secret(args)
    elif cmd == "no-fake":
        cmd_no_fake(args)
    else:
        print(f"未知断言: {cmd}", file=sys.stderr)
        return 2
    return 1 if FAIL else 0


if __name__ == "__main__":
    raise SystemExit(main())
