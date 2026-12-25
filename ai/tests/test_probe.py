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


def test_probe_success_default_prompt_and_metrics():
    payload = completion_payload(content="ok", prompt_tokens=8, completion_tokens=1, total_tokens=9)
    with upstream_client(json_transport(payload)) as (client, records):
        response = client.post("/v1/probe", json={"modelId": "moma-agri-72b"})
        assert response.status_code == 200
        data = response.json()
        assert data["ok"] is True
        assert data["available"] is True
        assert data["status"] == "正常"
        assert data["source"] == "active"
        assert data["degraded"] is False
        assert data["degradedReason"] is None
        assert data["error"] is None
        assert data["needsReview"] is True
        assert data["modelId"] == "moma-agri-72b"
        assert data["modelRequested"] == "moma-agri-72b"
        assert data["model"] == "DeepSeek-V4.1-Flash-1017"
        assert data["actualModel"] == "DeepSeek-V4.1-Flash-1017"
        assert data["configuredModel"] == "DeepSeek-V4.1-Flash"
        assert data["latencyMs"] > 0
        assert data["ttftMs"] > 0
        assert data["e2eMs"] > 0
        assert data["tokens"] == 9
        assert data["totalTokens"] == 9
        assert data["promptTokens"] == 8
        assert data["completionTokens"] == 1
        assert data["usage"]["totalTokens"] == 9
        assert data["availability"] == 100.0
        assert data["probedAt"].endswith("Z")
        assert data["boundary"]["realModel"] is True
        assert len(records) == 1
        sent = request_json(records[0])
        assert sent["stream"] is False
        assert sent["temperature"] == 0.0
        assert sent["max_tokens"] == 16
        assert sent["messages"][0]["role"] == "system"
        assert sent["messages"][-1] == {"role": "user", "content": "只回复ok"}


def test_probe_accepts_prompt_and_messages_shape():
    payload = completion_payload(content="ok", prompt_tokens=6, completion_tokens=1, total_tokens=7)
    with upstream_client(json_transport(payload)) as (client, records):
        data = client.post(
            "/v1/probe", json={"modelId": "moma-agri-72b", "prompt": "请只回复ok"}
        ).json()
        assert data["ok"] is True
        assert request_json(records[0])["messages"][-1]["content"] == "请只回复ok"

    with upstream_client(json_transport(payload)) as (client, records):
        data = client.post(
            "/v1/probe",
            json={"messages": [{"role": "user", "content": "ping"}], "maxTokens": 16},
        ).json()
        assert data["ok"] is True
        sent = request_json(records[0])
        assert sent["max_tokens"] == 16
        assert sent["messages"][0]["role"] == "system"
        assert sent["messages"][-1]["content"] == "ping"


def test_probe_missing_key_marks_unavailable():
    settings = make_settings(api_key="")
    with upstream_client(json_transport(completion_payload(content="ok")), settings=settings) as (client, records):
        response = client.post("/v1/probe", json={"prompt": "只回复ok"})
        assert response.status_code == 200
        data = response.json()
        assert data["ok"] is False
        assert data["available"] is False
        assert data["status"] == "不可用"
        assert data["source"] == "active"
        assert data["degraded"] is True
        assert data["needsReview"] is True
        assert data["tokens"] == 0
        assert data["totalTokens"] == 0
        assert data["availability"] == 0.0
        assert data["error"]
        assert "Key" in data["degradedReason"] or "密钥" in data["degradedReason"]
        assert data["boundary"]["realModel"] is False
        assert data["probedAt"].endswith("Z")
        assert len(records) == 0


def test_probe_timeout_marks_unavailable():
    def handler(request: httpx.Request):
        raise httpx.ReadTimeout("timed out", request=request)

    with upstream_client(handler_transport(handler)) as (client, _):
        data = client.post("/v1/probe", json={"prompt": "只回复ok"}).json()
        assert data["ok"] is False
        assert data["available"] is False
        assert data["status"] == "不可用"
        assert data["degraded"] is True
        assert "超时" in data["error"]
        assert data["totalTokens"] == 0


def test_probe_non_2xx_marks_unavailable_with_reason():
    def handler(request: httpx.Request):
        return httpx.Response(503, json={"error": {"message": "upstream overloaded"}}, request=request)

    with upstream_client(handler_transport(handler)) as (client, _):
        data = client.post("/v1/probe", json={"prompt": "只回复ok"}).json()
        assert data["ok"] is False
        assert data["available"] is False
        assert data["degraded"] is True
        assert "HTTP 503" in data["error"]
        assert data["totalTokens"] == 0


def test_probe_invalid_json_marks_unavailable():
    def handler(request: httpx.Request):
        return httpx.Response(200, content=b"service unavailable", request=request)

    with upstream_client(handler_transport(handler)) as (client, _):
        data = client.post("/v1/probe", json={"prompt": "只回复ok"}).json()
        assert data["ok"] is False
        assert data["available"] is False
        assert "JSON" in data["error"]


def test_probe_missing_usage_marks_unavailable():
    payload = completion_payload(content="ok")
    payload["usage"] = {}
    with upstream_client(json_transport(payload)) as (client, _):
        data = client.post("/v1/probe", json={"prompt": "只回复ok"}).json()
        assert data["ok"] is False
        assert data["available"] is False
        assert "用量" in data["error"]


@pytest.mark.parametrize(
    "body",
    [
        {"prompt": "x" * 1001},
        {"prompt": "   "},
        {"messages": []},
        {"messages": [{"role": "user", "content": "ok"}], "maxTokens": 0},
        {"messages": [{"role": "user", "content": "ok"}], "maxTokens": 2000},
    ],
)
def test_probe_validation_rejects_bad_input(body):
    with upstream_client(json_transport(completion_payload(content="ok"))) as (client, records):
        response = client.post("/v1/probe", json=body)
        assert response.status_code == 422
        data = response.json()
        assert data["error"]["code"] == "VALIDATION_FAILED"
        assert data["error"]["fields"]
        assert len(records) == 0
