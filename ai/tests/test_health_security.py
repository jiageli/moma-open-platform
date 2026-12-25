import json
import logging

import pytest

from tests.helpers import (
    SECRET,
    completion_payload,
    handler_transport,
    json_transport,
    make_settings,
    upstream_client,
)

from app.config import Settings


def test_health_configured_has_required_fields_and_no_secret():
    with upstream_client(json_transport(completion_payload())) as (client, _):
        response = client.get("/health")
        assert response.status_code == 200
        data = response.json()
        assert data["status"] == "ok"
        assert data["model_configured"] is True
        assert data["model"] == "DeepSeek-V4.1-Flash"
        assert data["provider"] == "openai-compatible"
        assert data["service"] == "moma-ai"
        assert data["version"] == "1.0.0"
        assert "capabilities" in data
        assert "model_trial" in data["capabilities"]
        assert "intent_route" in data["capabilities"]
        assert "model_probe" in data["capabilities"]
        assert SECRET not in response.text
        assert "Authorization" not in response.text


def test_health_missing_key_is_degraded_without_secret():
    settings = make_settings(api_key="")
    with upstream_client(json_transport(completion_payload()), settings=settings) as (client, _):
        response = client.get("/health")
        assert response.status_code == 200
        data = response.json()
        assert data["status"] == "degraded"
        assert data["model_configured"] is False
        assert data["model"] == "DeepSeek-V4.1-Flash"


def test_health_from_env_reads_llm_variables(monkeypatch):
    monkeypatch.setenv("MOMA_LLM_API_KEY", "env-only-key")
    monkeypatch.setenv("MOMA_LLM_BASE_URL", "http://example.invalid/v1")
    monkeypatch.setenv("MOMA_LLM_MODEL", "env-model")
    monkeypatch.setenv("MOMA_LLM_TIMEOUT_SECONDS", "12")
    monkeypatch.setenv("MOMA_LLM_MAX_TOKENS", "512")
    settings = Settings.from_env()
    assert settings.api_key == "env-only-key"
    assert settings.chat_completions_url == "http://example.invalid/v1/chat/completions"
    assert settings.model == "env-model"
    assert settings.timeout_seconds == 12.0
    assert settings.max_tokens == 512
    summary = settings.public_summary()
    assert "env-only-key" not in json.dumps(summary)
    assert summary["model_configured"] is True


def test_health_from_env_without_key(monkeypatch):
    monkeypatch.delenv("MOMA_LLM_API_KEY", raising=False)
    monkeypatch.delenv("MOMA_LLM_MODEL", raising=False)
    monkeypatch.delenv("MOMA_LLM_BASE_URL", raising=False)
    settings = Settings.from_env()
    assert settings.model_configured is False
    assert settings.model == "DeepSeek-V4.1-Flash"
    assert settings.timeout_seconds == 60.0
    assert settings.max_tokens == 2048
    assert settings.chat_completions_url == "http://36.137.99.178:30005/v1/chat/completions"


def test_validation_error_envelope_does_not_echo_input():
    with upstream_client(json_transport(completion_payload())) as (client, _):
        response = client.post(
            "/v1/trial",
            json={"messages": [{"role": "user", "content": "SECRET-INPUT-MARKER" * 600}]},
            headers={"X-Request-Id": "req-test-123"},
        )
        assert response.status_code == 422
        assert response.headers["X-Request-Id"] == "req-test-123"
        data = response.json()
        assert data["requestId"] == "req-test-123"
        assert data["error"]["code"] == "VALIDATION_FAILED"
        assert data["error"]["fields"]
        assert data["timestamp"].endswith("Z")
        assert "SECRET-INPUT-MARKER" not in response.text
        assert SECRET not in response.text


def test_unknown_path_returns_error_envelope():
    with upstream_client(json_transport(completion_payload())) as (client, _):
        response = client.get("/v1/not-found")
        assert response.status_code == 404
        data = response.json()
        assert data["error"]["code"] == "NOT_FOUND"
        assert data["requestId"]
        assert data["timestamp"]
        assert "fields" in data["error"]


def test_models_endpoint_lists_configured_model():
    with upstream_client(json_transport(completion_payload())) as (client, _):
        response = client.get("/v1/models")
        assert response.status_code == 200
        data = response.json()
        assert data["object"] == "list"
        assert data["data"][0]["id"] == "DeepSeek-V4.1-Flash"
        assert data["model_configured"] is True


def test_logs_do_not_contain_key_or_authorization(caplog):
    caplog.set_level(logging.INFO)
    with upstream_client(json_transport(completion_payload())) as (client, _):
        client.post("/v1/trial", json={"messages": [{"role": "user", "content": "日志脱敏测试"}]})
        client.get("/health")
    text = "\n".join(record.getMessage() for record in caplog.records)
    assert SECRET not in text
    assert "Authorization" not in text
    assert "Bearer" not in text


def test_config_repr_does_not_leak_key():
    settings = make_settings(api_key="repr-secret-key")
    assert "repr-secret-key" not in repr(settings)
    assert "repr-secret-key" not in json.dumps(settings.public_summary())
