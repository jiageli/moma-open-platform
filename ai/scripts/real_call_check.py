#!/usr/bin/env python3
"""Real upstream call check for the three MoMA AI capabilities.

The API key is read from MOMA_LLM_API_KEY only. Without a key the script exits
non-zero and never fabricates results. Evidence output contains no secret.
"""
from __future__ import annotations

import argparse
import json
import os
import sys
from pathlib import Path
from typing import Any

AI_ROOT = Path(__file__).resolve().parents[1]
REPO_ROOT = AI_ROOT.parent
for candidate in (str(AI_ROOT), str(REPO_ROOT)):
    if candidate not in sys.path:
        sys.path.insert(0, candidate)

from fastapi.testclient import TestClient  # noqa: E402

from app.config import Settings  # noqa: E402
from app.main import create_app  # noqa: E402


def _excerpt(text: Any, limit: int = 120) -> str:
    value = str(text or "").replace("\n", " ").strip()
    return value[:limit]


def _summary_trial(data: dict) -> dict:
    return {
        "status": data.get("status"),
        "degraded": data.get("degraded"),
        "degradedReason": data.get("degradedReason"),
        "model": data.get("model"),
        "actualModel": data.get("actualModel"),
        "configuredModel": data.get("configuredModel"),
        "latencyMs": data.get("latencyMs"),
        "usage": data.get("usage"),
        "needsReview": data.get("needsReview"),
        "replyExcerpt": _excerpt(data.get("reply")),
        "boundary": data.get("boundary"),
    }


def _summary_intent(data: dict) -> dict:
    return {
        "status": data.get("status"),
        "degraded": data.get("degraded"),
        "degradedReason": data.get("degradedReason"),
        "intent": data.get("intent"),
        "intentName": data.get("intentName"),
        "confidence": data.get("confidence"),
        "l1Type": data.get("l1Type"),
        "recommendedModel": data.get("recommendedModel"),
        "candidates": data.get("candidates"),
        "ruleCandidates": data.get("ruleCandidates"),
        "reason": _excerpt(data.get("reason"), 200),
        "model": data.get("model"),
        "latencyMs": data.get("latencyMs"),
        "usage": data.get("usage"),
        "needsReview": data.get("needsReview"),
        "boundary": data.get("boundary"),
    }


def _summary_probe(data: dict) -> dict:
    return {
        "ok": data.get("ok"),
        "available": data.get("available"),
        "status": data.get("status"),
        "degraded": data.get("degraded"),
        "degradedReason": data.get("degradedReason"),
        "model": data.get("model"),
        "actualModel": data.get("actualModel"),
        "configuredModel": data.get("configuredModel"),
        "latencyMs": data.get("latencyMs"),
        "ttftMs": data.get("ttftMs"),
        "tokens": data.get("tokens"),
        "availability": data.get("availability"),
        "source": data.get("source"),
        "probedAt": data.get("probedAt"),
        "error": data.get("error"),
        "needsReview": data.get("needsReview"),
        "boundary": data.get("boundary"),
    }


def main() -> int:
    parser = argparse.ArgumentParser(description="MoMA AI real upstream call check")
    parser.add_argument("--output", default="", help="Optional path for sanitized evidence JSON")
    args = parser.parse_args()

    settings = Settings.from_env()
    evidence: dict[str, Any] = {
        "capabilities": ["model_trial", "intent_route", "model_probe"],
        "configuredModel": settings.model,
        "model_configured": settings.model_configured,
        "provider": settings.provider,
        "service": settings.service_name,
        "version": settings.service_version,
        "baseUrlConfigured": bool(settings.base_url),
    }
    if not settings.model_configured:
        evidence["realCall"] = False
        evidence["note"] = (
            "MOMA_LLM_API_KEY 未注入，无法进行真实模型调用；未生成任何真实调用结果或证据。"
        )
        print(json.dumps(evidence, ensure_ascii=False, indent=2))
        if args.output:
            output = Path(args.output)
            output.parent.mkdir(parents=True, exist_ok=True)
            output.write_text(json.dumps(evidence, ensure_ascii=False, indent=2), encoding="utf-8")
        return 2

    app = create_app(settings=settings, transport=None)
    with TestClient(app) as client:
        trial_resp = client.post(
            "/v1/trial",
            json={
                "messages": [
                    {"role": "user", "content": "请用一句话说明水稻叶片发黄时如何判断是否需要追肥。"}
                ],
                "temperature": 0.2,
                "maxTokens": 128,
                "stream": False,
            },
            headers={"X-Request-Id": "realcheck-trial"},
        )
        intent_resp = client.post(
            "/v1/intent-route",
            json={"query": "水稻叶片出现黄斑，如何判断病害并施肥？"},
            headers={"X-Request-Id": "realcheck-intent"},
        )
        probe_resp = client.post(
            "/v1/probe",
            json={"prompt": "只回复ok"},
            headers={"X-Request-Id": "realcheck-probe"},
        )
        trial = trial_resp.json()
        intent = intent_resp.json()
        probe = probe_resp.json()

    evidence["realCall"] = True
    evidence["trial"] = _summary_trial(trial)
    evidence["intentRoute"] = _summary_intent(intent)
    evidence["probe"] = _summary_probe(probe)
    evidence["httpStatus"] = {
        "trial": trial_resp.status_code,
        "intentRoute": intent_resp.status_code,
        "probe": probe_resp.status_code,
    }
    ok = (
        trial_resp.status_code == 200
        and trial.get("status") == "ok"
        and trial.get("degraded") is False
        and bool(str(trial.get("reply") or "").strip())
        and intent_resp.status_code == 200
        and intent.get("status") == "ok"
        and intent.get("degraded") is False
        and bool(intent.get("ruleCandidates"))
        and probe_resp.status_code == 200
        and probe.get("ok") is True
        and probe.get("available") is True
        and probe.get("degraded") is False
        and int(probe.get("totalTokens") or 0) > 0
    )
    evidence["allReal"] = bool(ok)
    print(json.dumps(evidence, ensure_ascii=False, indent=2))
    if args.output:
        output = Path(args.output)
        output.parent.mkdir(parents=True, exist_ok=True)
        output.write_text(json.dumps(evidence, ensure_ascii=False, indent=2), encoding="utf-8")
    return 0 if ok else 1


if __name__ == "__main__":
    raise SystemExit(main())
