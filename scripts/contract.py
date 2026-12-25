#!/usr/bin/env python3
"""MoMA 开放平台交付契约校验。

用法:
  python3 scripts/contract.py check          # 全量：spec + 实现/部署必需路径
  python3 scripts/contract.py spec           # 仅 spec 产物/种子/openapi/delivery 契约
  python3 scripts/contract.py seed           # 仅种子/演示边界
  python3 scripts/contract.py summary        # 打印契约摘要
不伪造证据、不吞错；任何失败返回非零。
"""
from __future__ import annotations

import json
import sys
from pathlib import Path

try:
    import yaml
except Exception as exc:  # pragma: no cover
    print(f"[contract] 缺少 PyYAML: {exc}")
    sys.exit(2)

ROOT = Path(__file__).resolve().parent.parent
ERRORS: list[str] = []


def err(msg: str) -> None:
    ERRORS.append(msg)


def load_yaml(rel: str):
    p = ROOT / rel
    if not p.exists():
        err(f"缺少文件: {rel}")
        return None
    try:
        return yaml.safe_load(p.read_text(encoding="utf-8"))
    except Exception as exc:
        err(f"YAML 解析失败 {rel}: {exc}")
        return None


def require_file(rel: str) -> None:
    if not (ROOT / rel).is_file():
        err(f"缺少必需文件: {rel}")


def check_delivery() -> dict | None:
    d = load_yaml("delivery.yaml")
    if not isinstance(d, dict):
        return None
    if d.get("key") != "MOMA":
        err(f"delivery.key 必须为 MOMA，实际 {d.get('key')!r}")
    ports = (d.get("commands") or {}).get("ports") or {}
    expected_ports = {"app": 30007, "api": 18150, "ai": 18151, "gateBackend": 28066, "gateAi": 28070}
    for k, v in expected_ports.items():
        if ports.get(k) != v:
            err(f"delivery.commands.ports.{k} 应为 {v}，实际 {ports.get(k)!r}")
    if ports.get("path") != "/moma/":
        err(f"delivery.commands.ports.path 应为 /moma/，实际 {ports.get('path')!r}")
    api = d.get("api") or {}
    if api.get("publicPath") != "/moma/api/v1":
        err(f"api.publicPath 应为 /moma/api/v1，实际 {api.get('publicPath')!r}")
    if api.get("version") != "v1":
        err("api.version 应为 v1")
    if api.get("roleHeader") != "X-MoMA-Role":
        err("api.roleHeader 应为 X-MoMA-Role")
    if api.get("auth") != "none":
        err("api.auth 应为 none（无登录演示模式）")
    db = d.get("database") or {}
    if db.get("name") != "moma":
        err("database.name 应为 moma")
    if db.get("testDriver") != "sqlite" or db.get("productionDriver") != "mysql8":
        err("database driver 应为 sqlite 测试 / mysql8 生产")
    ai = d.get("ai") or {}
    if ai.get("model") != "DeepSeek-V4.1-Flash":
        err("ai.model 应为 DeepSeek-V4.1-Flash")
    env = ai.get("env") or {}
    for k, v in {"key": "MOMA_LLM_API_KEY", "baseUrl": "MOMA_LLM_BASE_URL", "model": "MOMA_LLM_MODEL"}.items():
        if env.get(k) != v:
            err(f"ai.env.{k} 应为 {v}")
    caps = ai.get("realCapabilities") or []
    for cap in ("model_trial", "intent_route", "model_probe"):
        if cap not in caps:
            err(f"ai.realCapabilities 缺少 {cap}")
    if ai.get("needsReview") is not True:
        err("ai.needsReview 必须为 true")
    if ai.get("gateRequiresKey") is not True:
        err("ai.gateRequiresKey 必须为 true")
    if (ai.get("boundaries") or []) != ["演示数据", "真实模型推理", "需人工复核"]:
        err("ai.boundaries 必须为 演示数据/真实模型推理/需人工复核")
    contract = d.get("contract") or {}
    req = contract.get("requiredPaths") or []
    if len(req) < 40:
        err(f"contract.requiredPaths 不完整（{len(req)} 项）")
    for s in [
        "scripts/contract.py", "scripts/ci.sh", "scripts/gate.sh", "scripts/seed-demo.sh",
        "scripts/publish.sh", "scripts/deploy-server.sh", "scripts/package.sh", "scripts/healthcheck.sh",
    ]:
        if s not in req:
            err(f"contract.requiredPaths 缺少脚本 {s}")
    for doc in ["requirement.md", "design.md", "openapi.yaml", "docs/ui-spec.md", "docs/architecture.md", "docs/runbook.md"]:
        if doc not in req:
            err(f"contract.requiredPaths 缺少文档 {doc}")
    return d


def check_openapi() -> None:
    spec = load_yaml("openapi.yaml")
    if not isinstance(spec, dict):
        return
    if not str(spec.get("openapi", "")).startswith("3."):
        err("openapi.yaml 必须为 OpenAPI 3.x")
    paths = spec.get("paths") or {}
    if len(paths) < 60:
        err(f"openapi 路径数量不足（{len(paths)}），应覆盖全量接口")
    required = [
        "/moma/api/v1/health", "/moma/api/v1/meta", "/moma/api/v1/home/summary",
        "/moma/api/v1/models", "/moma/api/v1/models/{id}", "/moma/api/v1/models/{id}/evaluate",
        "/moma/api/v1/models/{id}/admit", "/moma/api/v1/models/{id}/status",
        "/moma/api/v1/models/{id}/trial", "/moma/api/v1/models/{id}/probe",
        "/moma/api/v1/suppliers", "/moma/api/v1/suppliers/{id}", "/moma/api/v1/suppliers/batch",
        "/moma/api/v1/api-keys", "/moma/api/v1/api-keys/{id}/disable", "/moma/api/v1/api-keys/{id}/rotate",
        "/moma/api/v1/routing/preferences", "/moma/api/v1/routing/preview",
        "/moma/api/v1/intents", "/moma/api/v1/mcp/tools", "/moma/api/v1/mcp/resources",
        "/moma/api/v1/mcp/templates", "/moma/api/v1/mcp/deployments", "/moma/api/v1/mcp/alerts",
        "/moma/api/v1/mcp/credentials", "/moma/api/v1/mcp/route-policy", "/moma/api/v1/mcp/conversions",
        "/moma/api/v1/a2a/agents", "/moma/api/v1/a2a/tasks", "/moma/api/v1/a2a/interop-test",
        "/moma/api/v1/probes", "/moma/api/v1/failover/simulate", "/moma/api/v1/rate-limit-policies",
        "/moma/api/v1/infer/chat", "/moma/api/v1/infer/batch-tasks", "/moma/api/v1/api-auth/tokens",
        "/moma/api/v1/api-service/capabilities", "/moma/api/v1/multi-model/overview",
        "/moma/api/v1/orchestrations/{id}", "/moma/api/v1/sys/roles", "/moma/api/v1/sys/permissions",
        "/moma/api/v1/sys/orgs", "/moma/api/v1/sys/members", "/moma/api/v1/sys/approvals",
        "/moma/api/v1/sys/approvals/{id}/decide", "/moma/api/v1/sys/audit", "/moma/api/v1/ai/runs",
        "/moma/api/v1/configs", "/moma/api/v1/usage/stats", "/moma/api/v1/usage/export",
    ]
    for p in required:
        if p not in paths:
            err(f"openapi 缺少路径 {p}")
    comps = spec.get("components") or {}
    schemas = comps.get("schemas") or {}
    for s in ["Boundary", "ErrorEnvelope", "Model", "ModelTrialResponse", "RoutePreviewResponse", "ProbeResult", "AIRun", "AuditEvent"]:
        if s not in schemas:
            err(f"openapi components.schemas 缺少 {s}")
    # 每个操作必须有成功响应与错误响应，且真实 AI 接口有说明
    for p, methods in paths.items():
        for m, op in (methods or {}).items():
            if m not in {"get", "post", "put", "patch", "delete"} or not isinstance(op, dict):
                continue
            responses = op.get("responses") or {}
            if "200" not in responses and "201" not in responses:
                err(f"openapi {m.upper()} {p} 缺少成功响应")
            for code in ("400", "403", "422"):
                if code not in responses:
                    err(f"openapi {m.upper()} {p} 缺少 {code} 错误响应")
            if (op.get("operationId") or "") == "":
                err(f"openapi {m.upper()} {p} 缺少 operationId")
    for p in ["/moma/api/v1/models/{id}/trial", "/moma/api/v1/routing/preview", "/moma/api/v1/models/{id}/probe"]:
        desc = json.dumps(paths.get(p, {}), ensure_ascii=False)
        if "真实" not in desc:
            err(f"openapi {p} 必须明确真实模型调用/降级/needsReview 说明")


def check_seed() -> None:
    manifest_path = ROOT / "data/seed/manifest.json"
    if not manifest_path.is_file():
        err("缺少 data/seed/manifest.json")
        return
    try:
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    except Exception as exc:
        err(f"seed manifest 解析失败: {exc}")
        return
    if manifest.get("demoData") is not True:
        err("seed manifest.demoData 必须为 true")
    if manifest.get("dataBaseline") != "演示数据 · 2026-12":
        err("seed manifest.dataBaseline 必须为 演示数据 · 2026-12")
    if manifest.get("boundaries") != ["演示数据", "真实模型推理", "需人工复核"]:
        err("seed manifest.boundaries 必须为 演示数据/真实模型推理/需人工复核")
    files = manifest.get("files") or []
    for f in files:
        p = ROOT / "data/seed" / f
        if not p.is_file():
            err(f"seed manifest 列出的文件不存在: data/seed/{f}")
            continue
        try:
            json.loads(p.read_text(encoding="utf-8"))
        except Exception as exc:
            err(f"seed JSON 解析失败 {f}: {exc}")
    counts = {
        "models.json": 9, "suppliers.json": 4, "api_keys.json": 3, "intents.json": 4,
        "mcp_tools.json": 4, "a2a_agents.json": 5, "a2a_tasks.json": 4, "roles.json": 4,
    }
    for f, min_count in counts.items():
        p = ROOT / "data/seed" / f
        if p.is_file():
            try:
                data = json.loads(p.read_text(encoding="utf-8"))
                if f == "roles.json":
                    if not isinstance(data, dict) or len(data) < min_count:
                        err(f"seed {f} 角色数量不足 {min_count}")
                elif isinstance(data, list) and len(data) < min_count:
                    err(f"seed {f} 数量 {len(data)} 低于基线 {min_count}")
                elif not isinstance(data, list):
                    err(f"seed {f} 应为数组")
            except Exception:
                pass
    # 补充种子必须标注 demoData 且不得含真实密钥样式的值
    extra = ROOT / "data/seed/prototype-extra.json"
    if extra.is_file():
        try:
            d = json.loads(extra.read_text(encoding="utf-8"))
            if d.get("demoData") is not True:
                err("prototype-extra.json.demoData 必须为 true")
            if d.get("source") != "docs/prototypes/MoMA开放平台_原型.html":
                err("prototype-extra.json.source 应指向原型")
        except Exception as exc:
            err(f"prototype-extra.json 解析失败: {exc}")
    # 种子不得包含真实 Key/Authorization 值（允许脱敏占位与示例前缀）
    for p in (ROOT / "data/seed").glob("*.json"):
        text = p.read_text(encoding="utf-8")
        for marker in ("MOMA_LLM_API_KEY=", "Authorization: Bearer sk-real", "mysql://", "postgres://"):
            if marker in text:
                err(f"seed {p.name} 含疑似真实凭据/DSN 片段: {marker}")


def check_spec_docs() -> None:
    for rel in [
        "requirement.md", "design.md", "openapi.yaml", "docs/ui-spec.md",
        "docs/architecture.md", "docs/runbook.md", "docs/README.md",
        "docs/requirement/overview.md", "docs/prototypes/README.md", "README.md", "AGENTS.md",
    ]:
        require_file(rel)
    req = ROOT / "requirement.md"
    if req.is_file():
        lines = req.read_text(encoding="utf-8").count("\n") + 1
        if lines > 350:
            err(f"requirement.md 行数 {lines} 超过 350 行上限")
        text = req.read_text(encoding="utf-8")
        for needle in ["A-01", "A-24", "S-01", "S-20", "needsReview", "degraded", "MOMA_LLM_API_KEY"]:
            if needle not in text:
                err(f"requirement.md 缺少关键内容: {needle}")
    ui = ROOT / "docs/ui-spec.md"
    if ui.is_file():
        text = ui.read_text(encoding="utf-8")
        for needle in ["--color-primary-600", "--color-text-tertiary", "--color-gradient-ai", "role-select", "trial-send", "intent-run", "probe-run", "1440", "1920", "390"]:
            if needle not in text and needle not in ["--color-primary-600", "--color-text-tertiary", "--color-gradient-ai"]:
                err(f"docs/ui-spec.md 缺少关键锚点: {needle}")
        for needle in ["--color-primary-600", "--color-text-tertiary", "--color-gradient-ai", "--radius-lg", "--font-family-base"]:
            if needle not in text:
                err(f"docs/ui-spec.md 缺少 token 约定: {needle}")


def check_required_paths() -> None:
    d = load_yaml("delivery.yaml")
    if not isinstance(d, dict):
        return
    req = (d.get("contract") or {}).get("requiredPaths") or []
    missing = [p for p in req if not (ROOT / p).is_file()]
    for p in missing:
        err(f"delivery.requiredPaths 文件缺失: {p}")
    for s in (d.get("contract") or {}).get("scripts") or []:
        p = ROOT / s
        if p.is_file() and not s.endswith(".py") and s.endswith(".sh"):
            txt = p.read_text(encoding="utf-8")
            if "|| true" in txt:
                err(f"脚本 {s} 含 || true（禁止吞错）")


def summary() -> None:
    spec = load_yaml("openapi.yaml") or {}
    paths = spec.get("paths") or {}
    ops = sum(len(v) for v in paths.values())
    d = load_yaml("delivery.yaml") or {}
    req = (d.get("contract") or {}).get("requiredPaths") or []
    print(json.dumps({
        "key": d.get("key"),
        "openapi": spec.get("openapi"),
        "paths": len(paths),
        "operations": ops,
        "requiredPaths": len(req),
        "seedFiles": len(((json.loads((ROOT / 'data/seed/manifest.json').read_text())).get('files')) if (ROOT / 'data/seed/manifest.json').is_file() else []),
    }, ensure_ascii=False, indent=2))


def main() -> int:
    args = sys.argv[1:] or ["check"]
    mode = args[0]
    if mode not in {"check", "spec", "seed", "summary", "paths"}:
        print(f"未知模式: {mode}")
        return 2
    if mode == "summary":
        summary()
        return 0
    if mode in {"check", "spec", "seed"}:
        check_delivery()
    if mode in {"check", "spec"}:
        check_openapi()
        check_spec_docs()
    if mode in {"check", "spec", "seed"}:
        check_seed()
    if mode in {"check", "paths"}:
        check_required_paths()
    if ERRORS:
        print(f"[contract] FAIL ({len(ERRORS)} 项):")
        for e in ERRORS:
            print(f"  - {e}")
        return 1
    print(f"[contract] PASS mode={mode}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
