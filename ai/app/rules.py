"""Deterministic rule layer for intent routing.

The rule layer always produces candidates and a fallback decision. It never
depends on the upstream model and never invokes external agents or tools.
"""
from __future__ import annotations

import re
from typing import Any

DEFAULT_INTENTS: list[dict] = [
    {
        "code": "agri_qa",
        "name": "农业知识问答",
        "description": "农作物种植技术、政策法规、施肥用药咨询",
        "targetCapability": "模型 · 农业大模型",
        "backupCapability": "模型 · 作物长势分析13B",
        "enabled": True,
    },
    {
        "code": "pest_vision",
        "name": "病虫害图像诊断",
        "description": "输入作物叶片图片，识别病虫害类型与等级",
        "targetCapability": "智能体 · 植保决策智能体",
        "backupCapability": "模型 · 多模态病虫害识别",
        "enabled": True,
    },
    {
        "code": "data_calc",
        "name": "结构化数据分析",
        "description": "土壤墒情、气象时序数据统计与预测",
        "targetCapability": "工具 · 数据分析MCP工具",
        "backupCapability": "模型 · 作物长势分析13B",
        "enabled": True,
    },
    {
        "code": "content_gen",
        "name": "农技素材生成",
        "description": "生成培训图文、作业演示视频",
        "targetCapability": "模型 · 农田病害图谱生成",
        "backupCapability": "模型 · 农业大模型",
        "enabled": False,
    },
]

DEFAULT_MODELS: list[dict] = [
    {"id": "moma-agri-72b", "name": "农业大模型 72B", "score": 94.0, "latency": 186, "price": 0.008},
    {"id": "moma-agri-vl", "name": "多模态病虫害识别", "score": 92.0, "latency": 242, "price": 0.012},
    {"id": "agri-crop-13b", "name": "作物长势分析 13B", "score": 89.0, "latency": 142, "price": 0.004},
    {"id": "agri-diffusion-img", "name": "农田病害图谱生成", "score": 86.0, "latency": 410, "price": 0.06},
    {"id": "agri-video-gen", "name": "农事作业视频生成", "score": 83.0, "latency": 920, "price": 0.35},
    {"id": "moma-asr", "name": "农技语音识别", "score": 91.0, "latency": 95, "price": 0.002},
    {"id": "moma-tts", "name": "农技语音合成", "score": 88.0, "latency": 110, "price": 0.005},
    {"id": "bge-agri-embed", "name": "农业知识嵌入模型", "score": 90.0, "latency": 28, "price": 0.0005},
]

INTENT_KEYWORDS: dict[str, list[str]] = {
    "agri_qa": [
        "水稻", "小麦", "玉米", "作物", "种植", "施肥", "追肥", "农药", "病害", "虫害",
        "叶片", "黄斑", "发黄", "农技", "农业", "栽培", "土壤", "灌溉", "产量", "种植",
    ],
    "pest_vision": [
        "图片", "图像", "拍照", "识别", "病虫害", "诊断", "病斑", "视觉", "叶片图", "照片", "多模态",
    ],
    "data_calc": [
        "数据", "统计", "分析", "墒情", "气象", "时序", "预测", "计算", "报表", "趋势", "模型评估",
    ],
    "content_gen": [
        "生成", "素材", "图文", "视频", "培训", "海报", "宣传", "科普",
    ],
}

INTENT_MODEL_HINTS: dict[str, list[str]] = {
    "agri_qa": ["moma-agri-72b", "agri-crop-13b", "moma-agri-vl"],
    "pest_vision": ["moma-agri-vl", "moma-agri-72b", "agri-crop-13b"],
    "data_calc": ["agri-crop-13b", "moma-agri-72b", "bge-agri-embed"],
    "content_gen": ["agri-diffusion-img", "agri-video-gen", "moma-agri-72b"],
}

_MODEL_BY_ID = {item["id"]: item for item in DEFAULT_MODELS}


def _as_bool(value: Any, default: bool = True) -> bool:
    if value is None:
        return default
    if isinstance(value, bool):
        return value
    if isinstance(value, str):
        return value.strip().lower() not in {"false", "0", "off", "no", "停用", "禁用"}
    return bool(value)


def normalize_intents(raw: Any) -> list[dict]:
    if not isinstance(raw, list) or not raw:
        return [dict(item) for item in DEFAULT_INTENTS]
    normalized: list[dict] = []
    for entry in raw:
        if isinstance(entry, str):
            code = entry.strip()
            if not code:
                continue
            normalized.append(
                {
                    "code": code,
                    "name": code,
                    "description": "",
                    "targetCapability": "模型 · 通用推理",
                    "backupCapability": "模型 · 备用推理",
                    "enabled": True,
                }
            )
            continue
        if not isinstance(entry, dict):
            continue
        code = str(entry.get("code") or entry.get("intent") or "").strip()
        if not code:
            continue
        name = str(entry.get("name") or entry.get("intentName") or code).strip()
        description = str(
            entry.get("description") or entry.get("desc") or ""
        ).strip()
        target = str(
            entry.get("targetCapability") or entry.get("target") or f"模型 · {name}"
        ).strip()
        backup = str(
            entry.get("backupCapability") or entry.get("backup") or "模型 · 备用推理"
        ).strip()
        enabled = _as_bool(
            entry.get("enabled") if "enabled" in entry else entry.get("on"), True
        )
        normalized.append(
            {
                "code": code,
                "name": name,
                "description": description,
                "targetCapability": target,
                "backupCapability": backup,
                "enabled": enabled,
            }
        )
    if not normalized:
        return [dict(item) for item in DEFAULT_INTENTS]
    return normalized


def _enabled_intents(intents: list[dict]) -> list[dict]:
    enabled = [item for item in intents if item.get("enabled", True)]
    if enabled:
        return enabled
    return [dict(item) for item in DEFAULT_INTENTS]


def _l1_type(target: str) -> str:
    text = (target or "").strip().lower()
    if "智能体" in text or "agent" in text:
        return "agent"
    if "工具" in text or "tool" in text or "mcp" in text:
        return "tool"
    return "model"


def normalize_candidates(raw: Any) -> list[dict]:
    items: list[dict] = []
    if not isinstance(raw, list):
        return items
    for entry in raw:
        model_id = ""
        score: float | None = None
        reason = ""
        if isinstance(entry, str):
            model_id = entry.strip()
        elif isinstance(entry, dict):
            model_id = str(
                entry.get("modelId")
                or entry.get("id")
                or entry.get("model")
                or entry.get("name")
                or ""
            ).strip()
            raw_score = entry.get("score")
            if isinstance(raw_score, (int, float)) and not isinstance(raw_score, bool):
                score = float(raw_score)
            reason = str(entry.get("reason") or "").strip()
        if not model_id:
            continue
        meta = _MODEL_BY_ID.get(model_id)
        if score is None:
            score = float(meta["score"]) if meta else 80.0
        score = max(0.0, min(100.0, score))
        if not reason:
            if meta:
                reason = f"规则评分 {score:.0f}（延迟 {meta['latency']}ms）"
            else:
                reason = "规则候选评分"
        items.append(
            {
                "modelId": model_id,
                "model": model_id,
                "score": round(score, 2),
                "reason": reason[:200],
            }
        )
    deduped: dict[str, dict] = {}
    for item in items:
        current = deduped.get(item["modelId"])
        if current is None or item["score"] > current["score"]:
            deduped[item["modelId"]] = item
    return sorted(deduped.values(), key=lambda item: (-item["score"], item["modelId"]))


def _fallback_candidates(intent_code: str) -> list[dict]:
    hints = INTENT_MODEL_HINTS.get(intent_code, [])
    candidates: list[dict] = []
    for model_id in hints:
        meta = _MODEL_BY_ID.get(model_id)
        if meta:
            candidates.append(
                {
                    "modelId": model_id,
                    "model": model_id,
                    "score": float(meta["score"]),
                    "reason": f"规则评分 {meta['score']:.0f}（延迟 {meta['latency']}ms）",
                }
            )
    if not candidates:
        for meta in DEFAULT_MODELS[:4]:
            candidates.append(
                {
                    "modelId": meta["id"],
                    "model": meta["id"],
                    "score": float(meta["score"]),
                    "reason": f"规则评分 {meta['score']:.0f}（延迟 {meta['latency']}ms）",
                }
            )
    return sorted(candidates, key=lambda item: (-item["score"], item["modelId"]))[:5]


def _intent_hits(query: str, intent: dict) -> int:
    code = str(intent.get("code") or "")
    keywords = set(INTENT_KEYWORDS.get(code, []))
    name = str(intent.get("name") or "")
    description = str(intent.get("description") or "")
    for part in re.split(r"[，,。；;、/\s]+", name + " " + description):
        part = part.strip()
        if len(part) >= 2 and part not in {"模型", "智能体", "工具", "数据"}:
            keywords.add(part)
    if name and name in query:
        keywords.add(name)
    return sum(1 for word in keywords if word and word in query)


def describe_preference(preference: Any) -> str:
    if preference is None:
        return "均衡"
    if isinstance(preference, str):
        return preference.strip()[:120] or "均衡"
    if isinstance(preference, dict):
        parts: list[str] = []
        for key, label in (
            ("strategy", "策略"),
            ("name", "偏好"),
            ("defaultModel", "默认模型"),
            ("fallbackModel", "兜底模型"),
            ("providerSort", "供应商排序"),
            ("whitelistMode", "白名单模式"),
        ):
            value = preference.get(key)
            if value not in (None, "", [], {}):
                parts.append(f"{label}:{value}")
        return "，".join(parts)[:200] or "均衡"
    return str(preference)[:120]


def rule_route(
    query: str,
    preference: Any = None,
    raw_candidates: Any = None,
    raw_intents: Any = None,
) -> dict:
    intents = normalize_intents(raw_intents)
    enabled = _enabled_intents(intents)
    scored: list[tuple[int, dict]] = [( _intent_hits(query, item), item) for item in enabled]
    best_hits, choice = max(scored, key=lambda pair: pair[0])
    # Prefer a concrete domain intent when no keyword matched.
    if best_hits == 0:
        for item in enabled:
            if item.get("code") == "agri_qa":
                choice = item
                break
    target = str(choice.get("targetCapability") or f"模型 · {choice.get('name')}")
    backup = str(choice.get("backupCapability") or "模型 · 备用推理")
    candidates = normalize_candidates(raw_candidates)
    if not candidates:
        candidates = _fallback_candidates(str(choice.get("code")))
    candidates = candidates[:8]
    confidence = 0.4 + min(0.35, 0.1 * best_hits)
    pref_text = describe_preference(preference)
    reason = (
        f"规则匹配意图 {choice.get('code')}（{choice.get('name')}），命中关键词 {best_hits} 个；"
        f"按候选模型评分与预设策略（{pref_text}）排序，推荐 {candidates[0]['modelId']}。"
    )
    return {
        "intent": str(choice.get("code")),
        "intentName": str(choice.get("name")),
        "confidence": round(confidence, 2),
        "l1Type": _l1_type(target),
        "targetCapability": target,
        "backupCapability": backup,
        "recommendedModel": candidates[0]["modelId"],
        "candidates": candidates,
        "ruleCandidates": candidates,
        "reason": reason,
    }
