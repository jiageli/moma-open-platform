import json

import httpx
import pytest

from tests.helpers import (
    completion_payload,
    handler_transport,
    json_transport,
    make_settings,
    request_json,
    upstream_client,
)


def intent_answer(
    *,
    intent: str = "agri_qa",
    name: str = "农业知识问答",
    confidence: float = 0.93,
    l1_type: str = "model",
    recommended: str = "moma-agri-72b",
    candidates: list | None = None,
    reason: str = "规则候选与农业知识问答意图一致，均衡策略优先选择农业大模型 72B。",
    target: str = "模型 · 农业大模型",
    backup: str = "模型 · 作物长势分析 13B",
) -> str:
    payload = {
        "intent": intent,
        "intentName": name,
        "confidence": confidence,
        "l1Type": l1_type,
        "targetCapability": target,
        "backupCapability": backup,
        "recommendedModel": recommended,
        "candidates": candidates
        or [
            {"modelId": "moma-agri-72b", "score": 94, "reason": "综合评分最高且 ZDR 可用"},
            {"modelId": "agri-crop-13b", "score": 88, "reason": "成本更低，可作备选"},
        ],
        "reason": reason,
    }
    return json.dumps(payload, ensure_ascii=False)


def test_intent_route_success_and_rule_candidates():
    payload = completion_payload(content=intent_answer(), prompt_tokens=80, completion_tokens=50, total_tokens=130)
    with upstream_client(json_transport(payload)) as (client, records):
        response = client.post(
            "/v1/intent-route",
            json={"query": "水稻叶片出现黄斑，如何判断病害并施肥？", "routePref": {"strategy": "均衡"}},
        )
        assert response.status_code == 200
        data = response.json()
        assert data["status"] == "ok"
        assert data["degraded"] is False
        assert data["needsReview"] is True
        assert data["intent"] == "agri_qa"
        assert data["intentName"] == "农业知识问答"
        assert data["confidence"] == 0.93
        assert data["l1Type"] == "model"
        assert data["recommendedModel"] == "moma-agri-72b"
        assert data["selected"] == "moma-agri-72b"
        assert data["capability"] == "模型 · 农业大模型"
        assert data["targetCapability"] == "模型 · 农业大模型"
        assert data["backupCapability"] == "模型 · 作物长势分析 13B"
        assert data["ruleCandidates"]
        assert data["candidates"][0]["modelId"] == "moma-agri-72b"
        assert data["reason"].startswith("规则候选")
        assert data["rationale"] == data["reason"]
        assert data["model"] == "DeepSeek-V4.1-Flash-1017"
        assert data["latencyMs"] > 0
        assert data["usage"]["totalTokens"] == 130
        assert data["boundary"]["realModel"] is True
        assert "未执行" in data["executionNote"]
        assert len(records) == 1
        sent = request_json(records[0])
        system = sent["messages"][0]["content"]
        assert "只输出一个 JSON 对象" in system
        assert "agri_qa" in system
        assert "moma-agri-72b" in system
        assert "不得声称已经调用" in system
        assert sent["messages"][-1]["content"].startswith("用户请求：")


def test_intent_route_accepts_input_alias_and_prefixed_path():
    payload = completion_payload(content=intent_answer())
    with upstream_client(json_transport(payload)) as (client, records):
        response = client.post(
            "/moma-ai/api/v1/intent-route",
            json={"input": "水稻叶片出现黄斑，如何判断病害并施肥？"},
        )
        assert response.status_code == 200
        assert response.json()["status"] == "ok"
        assert len(records) == 1


def test_intent_route_retries_invalid_json_once():
    counter = {"n": 0}

    def handler(request: httpx.Request):
        counter["n"] += 1
        content = "这不是合法 JSON" if counter["n"] == 1 else intent_answer()
        return httpx.Response(
            200,
            json=completion_payload(content=content, total_tokens=60),
            request=request,
        )

    with upstream_client(handler_transport(handler)) as (client, records):
        data = client.post(
            "/v1/intent-route",
            json={"query": "水稻叶片出现黄斑，如何判断病害并施肥？"},
        ).json()
        assert data["status"] == "ok"
        assert data["degraded"] is False
        assert data["intent"] == "agri_qa"
        assert data["usage"]["totalTokens"] == 120
        assert len(records) == 2
        repair = request_json(records[1])["messages"]
        assert repair[-1]["role"] == "user"
        assert "未通过校验" in repair[-1]["content"]


def test_intent_route_invalid_json_both_attempts_degrades_with_rules():
    payload = completion_payload(content="{not valid json")
    with upstream_client(json_transport(payload)) as (client, records):
        data = client.post(
            "/v1/intent-route",
            json={"query": "水稻叶片出现黄斑，如何判断病害并施肥？"},
        ).json()
        assert data["status"] == "degraded"
        assert data["degraded"] is True
        assert data["needsReview"] is True
        assert data["ruleCandidates"]
        assert data["intent"] == "agri_qa"
        assert data["recommendedModel"] == data["ruleCandidates"][0]["modelId"]
        assert data["candidates"] == data["ruleCandidates"]
        assert "兜底" in data["degradedReason"]
        assert data["boundary"]["realModel"] is False
        assert len(records) == 2


def test_intent_route_hard_constraint_rejects_outside_model():
    bad = json.loads(intent_answer())
    bad["recommendedModel"] = "invented-model-999"
    payload = completion_payload(content=json.dumps(bad, ensure_ascii=False))
    with upstream_client(json_transport(payload)) as (client, records):
        data = client.post(
            "/v1/intent-route",
            json={"query": "水稻叶片出现黄斑，如何判断病害并施肥？"},
        ).json()
        assert data["status"] == "degraded"
        assert data["degraded"] is True
        assert "候选" in data["degradedReason"]
        assert data["recommendedModel"] in [c["modelId"] for c in data["ruleCandidates"]]
        assert data["ruleCandidates"]
        assert len(records) == 1


def test_intent_route_missing_key_uses_rule_fallback():
    settings = make_settings(api_key="")
    with upstream_client(json_transport(completion_payload(content=intent_answer())), settings=settings) as (client, records):
        data = client.post(
            "/v1/intent-route",
            json={"query": "水稻叶片出现黄斑，如何判断病害并施肥？"},
        ).json()
        assert data["status"] == "degraded"
        assert data["degraded"] is True
        assert data["ruleCandidates"]
        assert data["intent"] == "agri_qa"
        assert data["recommendedModel"] == data["ruleCandidates"][0]["modelId"]
        assert data["reason"].startswith("规则候选兜底")
        assert "Key" in data["degradedReason"] or "密钥" in data["degradedReason"]
        assert data["boundary"]["realModel"] is False
        assert len(records) == 0


def test_intent_route_custom_intents_candidates_and_preference():
    custom = intent_answer(
        intent="soil",
        name="土壤分析",
        confidence=0.88,
        l1_type="tool",
        recommended="custom-model",
        candidates=[
            {"modelId": "custom-model", "score": 88, "reason": "自定义候选"},
            {"modelId": "agri-crop-13b", "score": 84, "reason": "成本备选"},
        ],
        reason="输入涉及土壤墒情数据趋势，目标能力为数据分析工具。",
        target="工具 · 数据分析工具",
        backup="模型 · 农业大模型",
    )
    payload = completion_payload(content=custom)
    with upstream_client(json_transport(payload)) as (client, records):
        response = client.post(
            "/v1/intent-route",
            json={
                "input": "请分析土壤墒情数据趋势",
                "candidates": [
                    "agri-crop-13b",
                    {"modelId": "custom-model", "score": 88, "reason": "自定义候选"},
                ],
                "intents": [
                    {
                        "code": "soil",
                        "name": "土壤分析",
                        "description": "土壤墒情与气象数据分析",
                        "targetCapability": "工具 · 数据分析工具",
                        "backupCapability": "模型 · 农业大模型",
                        "enabled": True,
                    }
                ],
                "routePref": {"strategy": "成本优先"},
            },
        )
        data = response.json()
        assert data["status"] == "ok"
        assert data["intent"] == "soil"
        assert data["l1Type"] == "tool"
        assert data["recommendedModel"] == "custom-model"
        rule_ids = [item["modelId"] for item in data["ruleCandidates"]]
        assert "custom-model" in rule_ids
        sent_system = request_json(records[0])["messages"][0]["content"]
        assert "soil" in sent_system
        assert "成本优先" in sent_system


def test_intent_route_external_claim_retried_then_degrades():
    claim = intent_answer(reason="已调用植保决策智能体完成分析并返回推荐。")
    payload = completion_payload(content=claim)
    with upstream_client(json_transport(payload)) as (client, records):
        data = client.post(
            "/v1/intent-route",
            json={"query": "水稻叶片出现黄斑，如何判断病害并施肥？"},
        ).json()
        assert data["status"] == "degraded"
        assert data["degraded"] is True
        assert data["ruleCandidates"]
        assert len(records) == 2
        assert "外部" in data["degradedReason"] or "校验" in data["degradedReason"]


@pytest.mark.parametrize(
    "body",
    [
        {},
        {"query": "   "},
        {"query": "x" * 4001},
        {"query": "ok", "candidates": ["m"] * 31},
        {"query": "ok", "intents": [{}] * 51},
    ],
)
def test_intent_route_validation_rejects_bad_input(body):
    with upstream_client(json_transport(completion_payload(content=intent_answer()))) as (client, records):
        response = client.post("/v1/intent-route", json=body)
        assert response.status_code == 422
        data = response.json()
        assert data["error"]["code"] == "VALIDATION_FAILED"
        assert data["error"]["fields"]
        assert len(records) == 0
